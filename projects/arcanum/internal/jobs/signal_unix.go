//go:build unix

package jobs

import "syscall"

func signalGroup(group int, signal syscall.Signal) error { return syscall.Kill(-group, signal) }
