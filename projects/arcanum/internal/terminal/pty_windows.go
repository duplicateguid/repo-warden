//go:build windows

package terminal

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
)

// NewSession on Windows returns an error — PTY is only supported on Unix/WSL.
func NewSession(_ string, _, _ uint16) (*Session, error) {
	return nil, errors.New("interactive terminal not supported on Windows; use WSL")
}

func (s *Session) resize(_, _ uint16) error {
	return errors.New("resize not supported on Windows")
}

func generateID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
