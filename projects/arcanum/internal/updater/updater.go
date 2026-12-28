package updater

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/config"
)

const (
	// DefaultRepo is the GitHub repository the auto-updater pulls releases from.
	DefaultRepo = "duplicateguid/repo-warden"

	checkInterval         = 24 * time.Hour
	ghBinary              = "gh"
	ghAPICommand          = "api"
	ghReleaseCommand      = "release"
	ghDownloadCommand     = "download"
	ghRepoFlag            = "--repo"
	ghJQFlag              = "--jq"
	ghPatternFlag         = "-p"
	ghDirectoryFlag       = "-D"
	ghClobberFlag         = "--clobber"
	sudoBinary            = "sudo"
	sudoNonInteractive    = "-n"
	installCommand        = "install"
	installMode           = "755"
	moveCommand           = "mv"
	removeCommand         = "rm"
	forceFlag             = "-f"
	unixBinaryName        = "arc"
	windowsOSName         = "windows"
	updateCheckFileName   = "update-check"
	updateTempDirPattern  = "arc-update-*"
	stagedBinarySuffix    = ".new"
	jqTagName             = ".tag_name"
	jqBody                = ".body"
	devVersion            = "dev"
	reposPrefix           = "repos/"
	latestReleaseSuffix   = "/releases/latest"
	tagReleasePathPrefix  = "/releases/tags/"
	logPrefix             = "updater:"
	tagRequiredMessage    = "tag is required"
	updateAppliedMessage  = "update applied"
	ghMissingPathMessage  = "skipping update: gh not found on PATH"
	releaseNotFoundFormat = "release %s not found"
)

var (
	ErrUpdateApplied = errors.New(updateAppliedMessage)
	// ErrAlreadyInstalled reports that the requested version is the running one.
	ErrAlreadyInstalled = errors.New("version already installed")

	errElevatedPrivileges = errors.New("arcanum is installed in a protected location and updating it requires elevated privileges; run 'sudo arc update' from a terminal to update manually")

	runCommand            = defaultRunCommand
	runCommandPassthrough = defaultRunCommandPassthrough
	lookPath              = exec.LookPath
	removeFile            = os.Remove
	chmodFile             = os.Chmod
	osMkdirTemp           = os.MkdirTemp
	osRemoveAll           = os.RemoveAll
	moveFile              = defaultMoveFile
	renameFile            = os.Rename
	timeNow               = time.Now
	executablePath        = os.Executable
	configDirFn           = config.ConfigDir
	loadConfigFn          = config.Load
	readFile              = os.ReadFile
	writeFile             = os.WriteFile
	mkdirAll              = os.MkdirAll
	currentOS             = runtime.GOOS
	currentArch           = runtime.GOARCH
)

// CheckAndUpdate installs the latest release if it is newer than currentVersion,
// automatic updates are on and the last check was long enough ago. It returns
// the tag with ErrUpdateApplied after installing, and logs any other error. If
// ctx ends first, the check or the download is stopped and does not count as a
// check.
func CheckAndUpdate(ctx context.Context, currentVersion string) (string, error) {
	return updateToLatest(ctx, currentVersion, false, true)
}

// ForceUpdate installs the latest release if it is newer than currentVersion. It
// returns the tag with ErrUpdateApplied after installing.
func ForceUpdate(ctx context.Context, currentVersion string) (string, error) {
	return updateToLatest(ctx, currentVersion, true, false)
}

// ForceUpdateToVersion installs the release targetTag, which may be newer or
// older than currentVersion. A leading "v" is ignored on both, because release
// tags carry none. It returns the tag without the prefix, with ErrUpdateApplied
// after installing or ErrAlreadyInstalled when there is nothing to do.
func ForceUpdateToVersion(ctx context.Context, currentVersion, targetTag string) (string, error) {
	if shouldSkipVersion(currentVersion) {
		return "", nil
	}

	cleanTag := bareVersion(targetTag)
	if cleanTag == "" {
		return "", fmt.Errorf(tagRequiredMessage)
	}
	if cleanTag == bareVersion(currentVersion) {
		return cleanTag, ErrAlreadyInstalled
	}
	if !ghAvailable() {
		return "", nil
	}
	if err := releaseExists(ctx, cleanTag); err != nil {
		return "", err
	}

	recordCheckTime()
	if err := downloadRelease(ctx, cleanTag); err != nil {
		return "", err
	}

	return cleanTag, ErrUpdateApplied
}

// FetchReleaseBody returns the notes of the release tag.
func FetchReleaseBody(ctx context.Context, tag string) (string, error) {
	cleanTag := strings.TrimSpace(tag)
	if cleanTag == "" {
		return "", fmt.Errorf(tagRequiredMessage)
	}

	return ghReleaseField(ctx, releaseTagPath(cleanTag), jqBody)
}

func lastCheckTime() time.Time {
	contents, err := readFile(updateCheckPath())
	if err != nil {
		return time.Time{}
	}

	timestamp, err := strconv.ParseInt(strings.TrimSpace(string(contents)), 10, 64)
	if err != nil {
		return time.Time{}
	}

	return time.Unix(timestamp, 0)
}

func recordCheckTime() {
	configDir := configDirFn()
	if err := mkdirAll(configDir, 0o755); err != nil {
		log.Printf("%s failed to create config dir: %v", logPrefix, err)
		return
	}

	value := strconv.FormatInt(timeNow().Unix(), 10)
	if err := writeFile(updateCheckPath(), []byte(value), 0o644); err != nil {
		log.Printf("%s failed to record update check: %v", logPrefix, err)
	}
}

func updateToLatest(ctx context.Context, currentVersion string, force bool, swallowErrors bool) (string, error) {
	if shouldSkipVersion(currentVersion) {
		return "", nil
	}
	if !ghAvailable() {
		return "", nil
	}
	if !force {
		enabled, err := autoUpdateEnabled()
		if err != nil {
			return handleUpdateError(swallowErrors, "loading config: %w", err)
		}
		if !enabled || checkedRecently() {
			return "", nil
		}
	}

	defer func() {
		// A check cut short by the daemon stopping is made again when it is back.
		if ctx.Err() == nil {
			recordCheckTime()
		}
	}()

	latest, err := latestReleaseTag(ctx)
	if err != nil {
		return handleUpdateError(swallowErrors, "checking latest release: %w", err)
	}
	if !isNewer(currentVersion, latest) {
		return "", nil
	}
	if err := downloadRelease(ctx, latest); err != nil {
		return handleUpdateError(swallowErrors, "downloading release %s: %w", latest, err)
	}

	return latest, ErrUpdateApplied
}

func autoUpdateEnabled() (bool, error) {
	cfg, err := loadConfigFn()
	if err != nil {
		return false, err
	}
	if cfg == nil {
		return true, nil
	}

	return cfg.IsAutoUpdateEnabled(), nil
}

func checkedRecently() bool {
	lastChecked := lastCheckTime()
	if lastChecked.IsZero() {
		return false
	}

	return timeNow().Sub(lastChecked) < checkInterval
}

func ghAvailable() bool {
	_, err := lookPath(ghBinary)
	if err != nil {
		log.Printf("%s %s", logPrefix, ghMissingPathMessage)
		return false
	}

	return true
}

func latestReleaseTag(ctx context.Context) (string, error) {
	tag, err := ghReleaseField(ctx, latestReleasePath(), jqTagName)
	if err != nil {
		return "", err
	}
	if tag == "" || tag == "null" {
		return "", errors.New("latest release tag not found")
	}

	return tag, nil
}

func releaseExists(ctx context.Context, tag string) error {
	value, err := ghReleaseField(ctx, releaseTagPath(tag), jqTagName)
	if boundedexec.Interrupted(err) {
		return fmt.Errorf("looking up release %s: %w", tag, err)
	}
	if err != nil {
		return fmt.Errorf(releaseNotFoundFormat+": %w", tag, err)
	}
	if value == "" || value == "null" {
		return fmt.Errorf(releaseNotFoundFormat, tag)
	}

	return nil
}

func handleUpdateError(swallow bool, format string, args ...any) (string, error) {
	err := fmt.Errorf(format, args...)
	if swallow {
		log.Printf("%s %v", logPrefix, err)
		return "", nil
	}

	return "", err
}

func latestReleasePath() string {
	return reposPrefix + DefaultRepo + latestReleaseSuffix
}

func releaseTagPath(tag string) string {
	return reposPrefix + DefaultRepo + tagReleasePathPrefix + tag
}

func updateCheckPath() string {
	return filepath.Join(configDirFn(), updateCheckFileName)
}
