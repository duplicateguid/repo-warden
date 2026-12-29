package updater

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"udit.ca/arcanum/internal/boundedexec"
)

func downloadRelease(ctx context.Context, tag string) error {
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
		return downloadReleaseWithSudo(ctx, tag, execPath, binary)
	}

	return downloadReleaseToUserDir(ctx, tag, execPath, binary)
}

func downloadReleaseToUserDir(ctx context.Context, tag, execPath, binary string) error {
	tempDir, cleanup, err := makeTempDownloadDir()
	if err != nil {
		return err
	}
	defer cleanup()

	sourcePath, err := downloadVerifiedAsset(ctx, tag, binary, tempDir)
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

func downloadReleaseWithSudo(ctx context.Context, tag, execPath, binary string) error {
	tempDir, cleanup, err := makeTempDownloadDir()
	if err != nil {
		return err
	}
	defer cleanup()

	sourcePath, err := downloadVerifiedAsset(ctx, tag, binary, tempDir)
	if err != nil {
		return err
	}
	// The end of ctx does not stop this: only its own deadline does.
	return installWithSudo(context.WithoutCancel(ctx), sourcePath, execPath)
}

// installWithSudo writes the new binary next to execPath and renames it into
// place, so a failed write (a full disk, say) cannot truncate the old binary.
func installWithSudo(ctx context.Context, sourcePath, execPath string) error {
	stagePath := execPath + stagedBinarySuffix
	err := runSudo(ctx, installCommand, "-m", installMode, sourcePath, stagePath)
	if err == nil {
		err = runSudo(ctx, moveCommand, forceFlag, stagePath, execPath)
	}
	if err != nil {
		if removeErr := runSudo(ctx, removeCommand, forceFlag, stagePath); removeErr != nil {
			log.Printf("%s failed to remove %s: %v", logPrefix, stagePath, removeErr)
		}
		if boundedexec.Interrupted(err) {
			return fmt.Errorf("replacing %s: %w", execPath, err)
		}
		return fmt.Errorf("%w: %w", errElevatedPrivileges, err)
	}

	return nil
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
func downloadVerifiedAsset(ctx context.Context, tag, binary, dir string) (string, error) {
	if err := downloadReleaseAsset(ctx, tag, binary, dir); err != nil {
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
func downloadReleaseAsset(ctx context.Context, tag, binary, dir string) error {
	output, err := runCommand(ctx, downloadTimeout, ghBinary, downloadArgs(tag, binary, dir)...)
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

func needsSudo(dir string) bool {
	return dir == "/usr" || strings.HasPrefix(dir, "/usr/")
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
