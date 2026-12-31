package pueue

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	// pidFile is where pueued, in its runtime directory, writes its pid.
	pidFile = "pueue.pid"
	procDir = "/proc"
)

// removeStalePidFile removes a pid file that would keep pueued from starting.
// The file outlives a reboot, and pueued refuses to start while any process has
// the pid in it, or when it cannot read a number there.
func (c *Client) removeStalePidFile() error {
	path := filepath.Join(c.paths().run, pidFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	// Not trimmed: pueued does not either.
	pid, err := strconv.ParseUint(string(data), 10, 32)
	if err == nil && c.mayBePueued(pid) {
		return nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// mayBePueued is false only if the process is known to be gone, or to be
// something else. Without /proc nothing is known.
func (c *Client) mayBePueued(pid uint64) bool {
	if _, err := os.Stat(filepath.Join(c.procDir, "self", "comm")); err != nil {
		return true
	}
	name, err := os.ReadFile(filepath.Join(c.procDir, strconv.FormatUint(pid, 10), "comm"))
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	return err != nil || strings.TrimSpace(string(name)) == daemonName
}
