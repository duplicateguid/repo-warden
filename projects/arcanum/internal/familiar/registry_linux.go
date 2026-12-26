//go:build linux

package familiar

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const (
	procRoot = "/proc"
	// startTimeIndex is the position of starttime, field 22 of
	// /proc/<pid>/stat, among the fields after the command name, the second.
	startTimeIndex = 22 - 3
)

// Alive reports whether the process exists, whoever owns it.
func (systemProcesses) Alive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// StartTime returns the start time of the process in clock ticks since boot.
func (systemProcesses) StartTime(pid int) (string, bool) {
	stat, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "stat"))
	if err != nil {
		return "", false
	}
	return parseStartTime(string(stat))
}

// parseStartTime reads starttime from the content of /proc/<pid>/stat. The
// command name is in parentheses and may itself hold spaces and parentheses.
func parseStartTime(stat string) (string, bool) {
	end := strings.LastIndexByte(stat, ')')
	if end < 0 {
		return "", false
	}
	fields := strings.Fields(stat[end+1:])
	if len(fields) <= startTimeIndex {
		return "", false
	}
	return fields[startTimeIndex], true
}
