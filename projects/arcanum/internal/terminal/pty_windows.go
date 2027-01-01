//go:build windows

package terminal

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
)

var errUnsupported = errors.New("interactive terminal not supported on Windows; use WSL")

// NewSession on Windows returns an error — PTY is only supported on Unix/WSL.
func NewSession(_ string, _, _ uint16) (*Session, error) {
	return nil, errUnsupported
}

// NewCommandSession on Windows returns an error, as NewSession does.
func NewCommandSession(_ Command, _ string, _, _ uint16) (*Session, error) {
	return nil, errUnsupported
}

func (s *Session) resize(_, _ uint16) error {
	return errors.New("resize not supported on Windows")
}

func generateID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
