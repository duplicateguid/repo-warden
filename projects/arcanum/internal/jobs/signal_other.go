//go:build !unix

package jobs

import (
	"errors"
	"syscall"
)

// signalGroup does nothing: there are no process groups here.
func signalGroup(int, syscall.Signal) error { return errors.ErrUnsupported }
