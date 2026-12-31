package pueue

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// fakeProc is a /proc with one process, of the name given.
func fakeProc(t *testing.T, pid, name string) string {
	t.Helper()
	dir := t.TempDir()
	for _, process := range []string{"self", pid} {
		if err := os.Mkdir(filepath.Join(dir, process), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, process, "comm"), []byte(name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestEnsureRemovesAStalePidFile(t *testing.T) {
	const pid = "4242"
	own := strconv.Itoa(os.Getpid())
	tests := map[string]struct {
		content string // none for no file
		proc    func(t *testing.T) string
		kept    bool
	}{
		"no file":             {},
		"empty":               {content: ""},
		"garbage":             {content: "not a pid"},
		"a newline":           {content: pid + "\n"},
		"a process not there": {content: "99", proc: func(t *testing.T) string { return fakeProc(t, pid, daemonName) }},
		"another program":     {content: own},
		"pueued":              {content: pid, proc: func(t *testing.T) string { return fakeProc(t, pid, daemonName) }, kept: true},
		"without /proc":       {content: own, proc: func(t *testing.T) string { return t.TempDir() }, kept: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			c, _ := newFake(t)
			switch {
			case tt.proc != nil:
				c.procDir = tt.proc(t)
			case tt.content == own:
				if _, err := os.Stat(filepath.Join(procDir, own, "comm")); err != nil {
					t.Skip("the name of a process is read from /proc")
				}
			}
			if err := c.writeInstance(); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(c.paths().run, pidFile)
			if name != "no file" {
				if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := c.Ensure(t.Context()); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(path); (err == nil) != tt.kept {
				t.Errorf("pid file kept = %v, want %v", err == nil, tt.kept)
			}
		})
	}
}

func TestEnsureReportsAPidFileThatStays(t *testing.T) {
	c, f := newFake(t)
	if err := c.writeInstance(); err != nil {
		t.Fatal(err)
	}
	// A directory cannot be read as a file.
	if err := os.Mkdir(filepath.Join(c.paths().run, pidFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := c.Ensure(t.Context()); err == nil {
		t.Error("Ensure() succeeded")
	}
	if started := f.started(); len(started) > 0 {
		t.Errorf("started %v", started)
	}
}
