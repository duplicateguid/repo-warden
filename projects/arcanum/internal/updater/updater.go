package updater

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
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

type semanticVersion struct {
	major      int
	minor      int
	patch      int
	prerelease []string
}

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

// bareVersion returns version without surrounding space or a leading "v".
func bareVersion(version string) string {
	trimmed := strings.TrimSpace(version)
	return strings.TrimPrefix(strings.TrimPrefix(trimmed, "v"), "V")
}

func isNewer(current, latest string) bool {
	currentVersion, ok := parseVersion(current)
	if !ok {
		return false
	}

	latestVersion, ok := parseVersion(latest)
	if !ok {
		return false
	}

	return compareVersions(currentVersion, latestVersion) < 0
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

func ghReleaseField(path, jq string) (string, error) {
	output, err := runCommand(ghBinary, apiArgs(path, jq)...)
	if err != nil {
		trimmed := strings.TrimSpace(string(output))
		if trimmed == "" {
			return "", err
		}
		return "", fmt.Errorf("%w: %s", err, trimmed)
	}

	return strings.TrimSpace(string(output)), nil
}

func apiArgs(path, jq string) []string {
	return []string{ghAPICommand, path, ghJQFlag, jq}
}

func downloadRelease(tag string) error {
	execPath, err := executablePath()
	if err != nil {
		return fmt.Errorf("determining executable path: %w", err)
	}

	binary, err := releaseAssetName(currentOS, currentArch)
	if err != nil {
		return err
	}

	targetDir := filepath.Dir(execPath)
	if needsSudo(targetDir) && currentOS != windowsOSName {
		return downloadReleaseWithSudo(tag, execPath, binary)
	}

	return downloadReleaseToUserDir(tag, execPath, binary)
}

func downloadReleaseToUserDir(tag, execPath, binary string) error {
	tempDir, cleanup, err := makeTempDownloadDir()
	if err != nil {
		return err
	}
	defer cleanup()

	sourcePath, err := downloadVerifiedAsset(tag, binary, tempDir)
	if err != nil {
		return err
	}

	return installDownloadedBinary(sourcePath, execPath)
}

// installDownloadedBinary replaces the existing binary at execPath with the
// freshly downloaded one without ever leaving the user without a working binary.
// The new binary is first staged next to the target (on the same filesystem),
// made executable, then renamed over it in one atomic step. If any step fails
// the previous binary is untouched and the staged file is cleaned up. Releases
// are only built for Unix, where a running binary can be renamed over.
func installDownloadedBinary(sourcePath, execPath string) error {
	stagePath := execPath + stagedBinarySuffix
	// Clear any stale staged file from a previously interrupted update.
	if err := clearStaleFile(stagePath); err != nil {
		return err
	}
	if err := moveFile(sourcePath, stagePath); err != nil {
		return fmt.Errorf("staging downloaded binary: %w", err)
	}

	if err := ensureExecutable(stagePath); err != nil {
		_ = removeFile(stagePath)
		return err
	}

	if err := swapBinary(stagePath, execPath); err != nil {
		_ = removeFile(stagePath)
		return err
	}

	return nil
}

// clearStaleFile removes a path left over from a previously interrupted update.
// A missing file is fine; any other removal failure is returned so it surfaces
// before the caller attempts a move that would otherwise fail obscurely.
func clearStaleFile(path string) error {
	if err := removeFile(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("clearing stale file %s: %w", path, err)
	}

	return nil
}

// swapBinary renames the staged binary over execPath. The rename is atomic, so
// execPath holds either the old binary or the new one.
func swapBinary(stagePath, execPath string) error {
	if err := moveFile(stagePath, execPath); err != nil {
		return fmt.Errorf("installing downloaded binary: %w", err)
	}

	return nil
}

func downloadReleaseWithSudo(tag, execPath, binary string) error {
	tempDir, cleanup, err := makeTempDownloadDir()
	if err != nil {
		return err
	}
	defer cleanup()

	sourcePath, err := downloadVerifiedAsset(tag, binary, tempDir)
	if err != nil {
		return err
	}
	return installWithSudo(sourcePath, execPath)
}

// installWithSudo writes the new binary next to execPath and renames it into
// place, so a failed write (a full disk, say) cannot truncate the old binary.
func installWithSudo(sourcePath, execPath string) error {
	stagePath := execPath + stagedBinarySuffix
	err := runSudo(installCommand, "-m", installMode, sourcePath, stagePath)
	if err == nil {
		err = runSudo(moveCommand, forceFlag, stagePath, execPath)
	}
	if err != nil {
		if removeErr := runSudo(removeCommand, forceFlag, stagePath); removeErr != nil {
			log.Printf("%s failed to remove %s: %v", logPrefix, stagePath, removeErr)
		}
		return fmt.Errorf("%w: %w", errElevatedPrivileges, err)
	}

	return nil
}

func runSudo(args ...string) error {
	return runCommandPassthrough(sudoBinary, append([]string{sudoNonInteractive}, args...)...)
}

// makeTempDownloadDir creates a temporary directory under the updater config
// directory and returns a cleanup function that removes it. Downloads land here
// first so the running binary is never touched until a download succeeds.
func makeTempDownloadDir() (string, func(), error) {
	configDir := configDirFn()
	if err := mkdirAll(configDir, 0o755); err != nil {
		return "", nil, fmt.Errorf("creating updater state directory: %w", err)
	}

	tempDir, err := osMkdirTemp(configDir, updateTempDirPattern)
	if err != nil {
		return "", nil, fmt.Errorf("creating temporary download directory: %w", err)
	}

	cleanup := func() {
		_ = osRemoveAll(tempDir)
	}

	return tempDir, cleanup, nil
}

// downloadVerifiedAsset downloads the asset and the release's checksum file into
// dir and returns the asset's path once its checksum has been confirmed.
func downloadVerifiedAsset(tag, binary, dir string) (string, error) {
	if err := downloadReleaseAsset(tag, binary, dir); err != nil {
		return "", err
	}

	path := filepath.Join(dir, binary)
	if err := verifyDownloadedBinary(path, binary, filepath.Join(dir, checksumsFileName)); err != nil {
		return "", fmt.Errorf("refusing to install release %s: %w", tag, err)
	}

	return path, nil
}

// downloadReleaseAsset runs `gh release download` for the binary and the
// checksum file and, on failure, includes the captured combined output in the
// returned error so callers (and the UI) get the real cause instead of a bare
// "exit status 1".
func downloadReleaseAsset(tag, binary, dir string) error {
	output, err := runCommand(ghBinary, downloadArgs(tag, binary, dir)...)
	if err != nil {
		return newDownloadError(err, output)
	}

	return nil
}

func newDownloadError(err error, output []byte) error {
	trimmed := strings.TrimSpace(string(output))
	if trimmed == "" {
		return err
	}

	return fmt.Errorf("%w: %s", err, trimmed)
}

func downloadArgs(tag, binary, targetDir string) []string {
	return []string{
		ghReleaseCommand,
		ghDownloadCommand,
		tag,
		ghRepoFlag,
		DefaultRepo,
		ghPatternFlag,
		binary,
		ghPatternFlag,
		checksumsFileName,
		ghDirectoryFlag,
		targetDir,
		ghClobberFlag,
	}
}

func ensureExecutable(path string) error {
	if currentOS == windowsOSName {
		return nil
	}

	if err := chmodFile(path, 0o755); err != nil {
		return fmt.Errorf("setting executable permissions: %w", err)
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

func shouldSkipVersion(version string) bool {
	trimmed := strings.TrimSpace(version)
	return trimmed == "" || trimmed == devVersion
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

func needsSudo(dir string) bool {
	return dir == "/usr" || strings.HasPrefix(dir, "/usr/")
}

func parseVersion(input string) (semanticVersion, bool) {
	trimmed := bareVersion(input)
	if trimmed == "" || trimmed == devVersion {
		return semanticVersion{}, false
	}

	core, prerelease := splitBuildAndPrerelease(trimmed)
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return semanticVersion{}, false
	}

	major, ok := parseNumericIdentifier(parts[0])
	if !ok {
		return semanticVersion{}, false
	}
	minor, ok := parseNumericIdentifier(parts[1])
	if !ok {
		return semanticVersion{}, false
	}
	patch, ok := parseNumericIdentifier(parts[2])
	if !ok {
		return semanticVersion{}, false
	}

	version := semanticVersion{major: major, minor: minor, patch: patch}
	if prerelease == "" {
		return version, true
	}

	identifiers := strings.Split(prerelease, ".")
	for _, identifier := range identifiers {
		if !validPrereleaseIdentifier(identifier) {
			return semanticVersion{}, false
		}
	}
	version.prerelease = identifiers

	return version, true
}

func splitBuildAndPrerelease(version string) (string, string) {
	withoutBuild := version
	if index := strings.Index(withoutBuild, "+"); index >= 0 {
		withoutBuild = withoutBuild[:index]
	}

	if index := strings.Index(withoutBuild, "-"); index >= 0 {
		return withoutBuild[:index], withoutBuild[index+1:]
	}

	return withoutBuild, ""
}

func parseNumericIdentifier(value string) (int, bool) {
	if !validNumericIdentifier(value) {
		return 0, false
	}

	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 0 {
		return 0, false
	}

	return parsed, true
}

func validNumericIdentifier(value string) bool {
	if value == "" {
		return false
	}
	if len(value) > 1 && value[0] == '0' {
		return false
	}

	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}

	return true
}

func validPrereleaseIdentifier(value string) bool {
	if value == "" {
		return false
	}
	if numericPrereleaseIdentifier(value) {
		return true
	}

	for _, character := range value {
		if (character >= '0' && character <= '9') || (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z') || character == '-' {
			continue
		}
		return false
	}

	return true
}

func compareVersions(current, latest semanticVersion) int {
	if current.major != latest.major {
		return compareInts(current.major, latest.major)
	}
	if current.minor != latest.minor {
		return compareInts(current.minor, latest.minor)
	}
	if current.patch != latest.patch {
		return compareInts(current.patch, latest.patch)
	}

	return comparePrerelease(current.prerelease, latest.prerelease)
}

func comparePrerelease(current, latest []string) int {
	if len(current) == 0 && len(latest) == 0 {
		return 0
	}
	if len(current) == 0 {
		return 1
	}
	if len(latest) == 0 {
		return -1
	}

	limit := len(current)
	if len(latest) < limit {
		limit = len(latest)
	}

	for index := 0; index < limit; index++ {
		result := comparePrereleaseIdentifier(current[index], latest[index])
		if result != 0 {
			return result
		}
	}

	return compareInts(len(current), len(latest))
}

func comparePrereleaseIdentifier(current, latest string) int {
	currentNumeric := numericPrereleaseIdentifier(current)
	latestNumeric := numericPrereleaseIdentifier(latest)

	switch {
	case currentNumeric && latestNumeric:
		currentNumber, _ := strconv.Atoi(current)
		latestNumber, _ := strconv.Atoi(latest)
		return compareInts(currentNumber, latestNumber)
	case currentNumeric:
		return -1
	case latestNumeric:
		return 1
	default:
		return strings.Compare(current, latest)
	}
}

func numericPrereleaseIdentifier(value string) bool {
	return validNumericIdentifier(value)
}

func compareInts(current, latest int) int {
	switch {
	case current < latest:
		return -1
	case current > latest:
		return 1
	default:
		return 0
	}
}

func defaultRunCommand(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).CombinedOutput()
}

func defaultRunCommandPassthrough(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// defaultMoveFile moves source to dest, preferring an atomic rename and falling
// back to a copy only when the two paths live on different filesystems (rename
// returns EXDEV in that case). Any other rename error is returned unchanged so
// real failures such as permission errors are not masked by the copy fallback.
// On the copy fallback the source is removed afterwards so the operation keeps
// true move semantics and does not leak the original file across filesystems.
func defaultMoveFile(source, dest string) error {
	err := renameFile(source, dest)
	if err == nil {
		return nil
	}
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}

	if copyErr := copyFileContents(source, dest); copyErr != nil {
		return copyErr
	}
	if removeErr := removeFile(source); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
		return fmt.Errorf("removing source after cross-filesystem copy: %w", removeErr)
	}

	return nil
}

func copyFileContents(source, dest string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() {
		_ = input.Close()
	}()

	output, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}

	if _, err := io.Copy(output, input); err != nil {
		_ = output.Close()
		return err
	}

	return output.Close()
}
