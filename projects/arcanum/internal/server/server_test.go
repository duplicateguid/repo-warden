package server

import (
	"io"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/platform"
)

func TestNew(t *testing.T) {
	cfg := &config.Config{ServerPort: 9999}
	srv := New(cfg, nil, "test")
	if srv.Handler() == nil {
		t.Fatal("handler should not be nil")
	}
	if want := platform.Current(); srv.capabilities != want {
		t.Errorf("capabilities = %+v, want %+v", srv.capabilities, want)
	}
	// Also test with a custom log writer.
	srv2 := New(cfg, io.Discard, "test")
	if srv2.Handler() == nil {
		t.Fatal("handler should not be nil")
	}
}

func TestPrefixedLog(t *testing.T) {
	var out strings.Builder
	log := prefixedLog(&out, "security: ")
	log("scanned %d repos", 2)
	log("done")
	if want := "security: scanned 2 repos\nsecurity: done\n"; out.String() != want {
		t.Fatalf("got %q, want %q", out.String(), want)
	}
}
