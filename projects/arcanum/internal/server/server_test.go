package server

import (
	"io"
	"testing"

	"udit.ca/arcanum/internal/config"
)

func TestNew(t *testing.T) {
	cfg := &config.Config{ServerPort: 9999}
	srv := New(cfg, nil, "test")
	if srv.Handler() == nil {
		t.Fatal("handler should not be nil")
	}
	// Also test with a custom log writer.
	srv2 := New(cfg, io.Discard, "test")
	if srv2.Handler() == nil {
		t.Fatal("handler should not be nil")
	}
}
