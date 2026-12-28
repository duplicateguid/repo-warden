package updater

import (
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

func CheckAndUpdate(currentVersion string) (string, error) {
	return updateToLatest(currentVersion, false, true)
}

func ForceUpdate(currentVersion string) (string, error) {
	return updateToLatest(currentVersion, true, false)
}

// ForceUpdateToVersion installs the release targetTag, which may be newer or
// older than currentVersion. A leading "v" is ignored on both, because release
// tags carry none. It returns the tag without the prefix, with ErrUpdateApplied
// after installing or ErrAlreadyInstalled when there is nothing to do.
func ForceUpdateToVersion(currentVersion, targetTag string) (string, error) {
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
	if err := releaseExists(cleanTag); err != nil {
		return "", err
	}

	recordCheckTime()
	if err := downloadRelease(cleanTag); err != nil {
		return "", err
	}

	return cleanTag, ErrUpdateApplied
}

func FetchReleaseBody(tag string) (string, error) {
	cleanTag := strings.TrimSpace(tag)
	if cleanTag == "" {
		return "", fmt.Errorf(tagRequiredMessage)
	}

	return ghReleaseField(releaseTagPath(cleanTag), jqBody)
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

func updateToLatest(currentVersion string, force bool, swallowErrors bool) (string, error) {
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

	defer recordCheckTime()

	latest, err := latestReleaseTag()
	if err != nil {
		return handleUpdateError(swallowErrors, "checking latest release: %w", err)
	}
	if !isNewer(currentVersion, latest) {
		return "", nil
	}
	if err := downloadRelease(latest); err != nil {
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

func latestReleaseTag() (string, error) {
	tag, err := ghReleaseField(latestReleasePath(), jqTagName)
	if err != nil {
		return "", err
	}
	if tag == "" || tag == "null" {
		return "", errors.New("latest release tag not found")
	}

	return tag, nil
}

func releaseExists(tag string) error {
	value, err := ghReleaseField(releaseTagPath(tag), jqTagName)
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
