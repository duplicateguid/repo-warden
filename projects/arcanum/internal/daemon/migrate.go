package daemon

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

// Injection points for the migration's privileged steps.
var (
	runSudoFn    = runSudoImpl
	fileExistsFn = fileExists
	// chmodFileFn is a seam over (*os.File).Chmod so the failure path of the
	// atomic copy is testable.
	chmodFileFn = func(f *os.File, mode os.FileMode) error { return f.Chmod(mode) }
)

// MigrationResult describes what happened to a pre-existing system-scope
// install. A nil result means there was nothing to migrate.
type MigrationResult struct {
	// Stopped reports whether the legacy service was stopped and disabled.
	// When false the legacy service is still running and would contend with
	// the user service for the listen port, so installation must not proceed.
	Stopped bool
	// Removed reports whether the legacy unit and logrotate files were deleted.
	Removed bool
	// LegacyRestored reports that the user service failed to start and the
	// legacy system service was brought back, so the host still has a daemon.
	LegacyRestored bool
	// LogsCopiedTo is the destination of the migrated log file, if any.
	LogsCopiedTo string
	// ManualSteps lists commands the user must run themselves, populated when
	// a privileged step could not be performed non-interactively.
	ManualSteps []string
}

// ErrLegacyServiceRunning is returned when a system-scope install was found
// but could not be shut down without an interactive sudo prompt. Installing
// the user service anyway would leave two daemons competing for the port.
var ErrLegacyServiceRunning = fmt.Errorf(
	"a system-wide arcanum service is installed and could not be stopped automatically")

// migrateFromSystemService shuts down a pre-existing system-scope install so
// the user service can take over the listen port. It deliberately does *not*
// delete anything: the legacy unit stays on disk until completeMigration is
// called, so a failure to start the user service can be undone by
// restoreLegacyService.
//
// The legacy unit lives in /etc, so every step here needs root. sudo is
// invoked non-interactively: when it is unavailable the migration reports the
// exact commands to run rather than prompting for a password from a context
// that may not be a terminal.
func migrateFromSystemService() *MigrationResult {
	if !fileExistsFn(legacySystemUnitPath) {
		return nil
	}

	result := &MigrationResult{}
	result.Stopped = stopLegacyService()
	if !result.Stopped {
		result.ManualSteps = []string{
			"sudo systemctl stop " + ServiceName,
			"sudo systemctl disable " + ServiceName,
			"sudo rm -f " + legacySystemUnitPath + " " + legacyLogrotatePath,
			"sudo systemctl daemon-reload",
		}
	}
	return result
}

// completeMigration deletes the legacy unit now that the user service is up.
// Doing it here rather than during the shutdown means the old service remains
// restorable for the whole window in which the new one might fail to start.
func completeMigration(result *MigrationResult) {
	if result == nil || !result.Stopped {
		return
	}
	result.Removed = removeLegacyFiles()
	if !result.Removed {
		result.ManualSteps = []string{
			"sudo rm -f " + legacySystemUnitPath + " " + legacyLogrotatePath,
			"sudo systemctl daemon-reload",
		}
	}
}

// restoreLegacyService brings the system-scope service back after the user
// service failed to start, so a failed upgrade leaves the machine with a
// working daemon rather than none. When the restore itself fails — sudo has
// usually expired by then — the commands are reported for the user to run.
func restoreLegacyService(result *MigrationResult) {
	if result == nil || !result.Stopped {
		return
	}
	result.Stopped = false
	if runSudoFn("systemctl", "enable", ServiceName) == nil &&
		runSudoFn("systemctl", "start", ServiceName) == nil {
		result.LegacyRestored = true
		return
	}
	result.ManualSteps = []string{
		"sudo systemctl enable " + ServiceName,
		"sudo systemctl start " + ServiceName,
	}
}

// stopLegacyService disables and then stops the system-scope unit. Disabling
// comes first because it is the reversible half: if the stop then fails the
// enabled state is restored, so the service is left exactly as it was found —
// running and enabled — rather than stopped-but-forgotten with no caller left
// to restore it.
func stopLegacyService() bool {
	if runSudoFn("systemctl", "disable", ServiceName) != nil {
		return false
	}
	if runSudoFn("systemctl", "stop", ServiceName) != nil {
		_ = runSudoFn("systemctl", "enable", ServiceName)
		return false
	}
	return true
}

// removeLegacyFiles deletes the system unit and logrotate config. The old log
// directory under /var/log is left alone: it holds the user's history, and
// deleting it is not required for the migration to be correct.
func removeLegacyFiles() bool {
	if runSudoFn("rm", "-f", legacySystemUnitPath, legacyLogrotatePath) != nil {
		return false
	}
	return runSudoFn("systemctl", "daemon-reload") == nil
}

// migrateLegacyLogs copies the previous log file into the user log directory
// so history survives the move. The old file is owned by the user (the legacy
// installer chowned it) but sits under root-owned /var/log, so it is copied
// rather than moved and the original is left in place.
func migrateLegacyLogs(home string) (string, error) {
	if !fileExistsFn(legacyLogFile) {
		return "", nil
	}
	dest := LogFilePath(home)
	if fileExistsFn(dest) {
		return "", nil
	}
	if err := mkdirAllFn(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	if err := copyFile(legacyLogFile, dest); err != nil {
		return "", err
	}
	return dest, nil
}

// copyFile copies src to dest atomically: the bytes land in a temporary
// sibling that is only renamed into place once the copy and close have both
// succeeded. A partial destination would otherwise be indistinguishable from a
// completed migration, and migrateLegacyLogs would skip the copy forever after.
func copyFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	tmp, err := os.CreateTemp(filepath.Dir(dest), filepath.Base(dest)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if err := writeTempCopy(tmp, in); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := renameFn(tmpName, dest); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// writeTempCopy streams in into tmp and closes tmp, reporting the first
// failure. os.CreateTemp makes the file 0600, so the mode is widened to match
// what a plain create would have produced.
func writeTempCopy(tmp *os.File, in io.Reader) error {
	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := chmodFileFn(tmp, 0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	return tmp.Close()
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// runSudoImpl runs a command under non-interactive sudo. -n makes sudo fail
// immediately rather than block on a password prompt when there is no cached
// credential.
func runSudoImpl(args ...string) error {
	cmd := exec.Command("sudo", append([]string{"-n"}, args...)...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
