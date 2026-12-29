package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestXDGPaths(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		home    string
		fn      func(string) string
		wantRel string
		wantAbs string
	}{
		{
			name:    "unit path default",
			home:    "/home/alice",
			fn:      UnitPath,
			wantAbs: "/home/alice/.config/systemd/user/arcanum.service",
		},
		{
			name:    "unit path honours XDG_CONFIG_HOME",
			env:     map[string]string{"XDG_CONFIG_HOME": "/xdg/cfg"},
			home:    "/home/alice",
			fn:      UnitPath,
			wantAbs: "/xdg/cfg/systemd/user/arcanum.service",
		},
		{
			name:    "unit path ignores relative XDG_CONFIG_HOME",
			env:     map[string]string{"XDG_CONFIG_HOME": "relative/cfg"},
			home:    "/home/alice",
			fn:      UnitPath,
			wantAbs: "/home/alice/.config/systemd/user/arcanum.service",
		},
		{
			name:    "log dir default",
			home:    "/home/alice",
			fn:      LogDir,
			wantAbs: "/home/alice/.local/state/arcanum/logs",
		},
		{
			name:    "log dir honours XDG_STATE_HOME",
			env:     map[string]string{"XDG_STATE_HOME": "/xdg/state"},
			home:    "/home/alice",
			fn:      LogDir,
			wantAbs: "/xdg/state/arcanum/logs",
		},
		{
			name:    "log file default",
			home:    "/home/alice",
			fn:      LogFilePath,
			wantAbs: "/home/alice/.local/state/arcanum/logs/arcanum.log",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubDaemonDeps(t)
			getenvFn = func(k string) string { return tc.env[k] }

			if got := tc.fn(tc.home); got != tc.wantAbs {
				t.Errorf("got %q, want %q", got, tc.wantAbs)
			}
		})
	}
}

func TestHomeDir(t *testing.T) {
	tests := []struct {
		name    string
		stub    func() (string, error)
		want    string
		wantErr bool
	}{
		{name: "success", stub: func() (string, error) { return "/home/bob", nil }, want: "/home/bob"},
		{name: "failure", stub: func() (string, error) { return "", errStub }, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubDaemonDeps(t)
			userHomeDir = tc.stub

			got, err := homeDir()
			if (err != nil) != tc.wantErr {
				t.Fatalf("homeDir() error = %v, wantErr %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("homeDir() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEnsureLogDir(t *testing.T) {
	home := stubDaemonDeps(t)

	if err := EnsureLogDir(home); err != nil {
		t.Fatalf("EnsureLogDir() unexpected error: %v", err)
	}
	if info, err := os.Stat(LogDir(home)); err != nil || !info.IsDir() {
		t.Fatalf("log dir not created: err=%v", err)
	}
}

func TestWriteUserFile(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		home := stubDaemonDeps(t)
		path := filepath.Join(home, "nested", "unit.service")

		if err := writeUserFile(path, "hello"); err != nil {
			t.Fatalf("writeUserFile() unexpected error: %v", err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("reading written file: %v", err)
		}
		if string(data) != "hello" {
			t.Errorf("content = %q, want %q", data, "hello")
		}
	})

	t.Run("mkdir failure", func(t *testing.T) {
		home := stubDaemonDeps(t)
		mkdirAllFn = func(string, os.FileMode) error { return errStub }

		err := writeUserFile(filepath.Join(home, "x", "unit.service"), "hello")
		if err == nil {
			t.Fatal("writeUserFile() expected error, got nil")
		}
		if !strings.Contains(err.Error(), "creating") {
			t.Errorf("error = %v, want it to mention creating", err)
		}
	})
}

func TestRenderTemplate(t *testing.T) {
	tests := []struct {
		name     string
		tmpl     string
		data     any
		want     string
		wantErr  bool
		contains string
	}{
		{name: "simple", tmpl: "hi {{.Home}}", data: serviceData{Home: "/h"}, want: "hi /h"},
		{name: "parse error", tmpl: "{{", data: nil, wantErr: true},
		{name: "execute error", tmpl: "{{.Missing}}", data: 42, wantErr: true},
		{
			name:     "service unit",
			tmpl:     serviceTemplate,
			data:     serviceData{BinaryPath: "/usr/bin/arc", Home: "/h", EnvFile: "/h/env"},
			contains: "ExecStart=/usr/bin/arc daemon foreground",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := renderTemplate(tc.tmpl, tc.data)
			if (err != nil) != tc.wantErr {
				t.Fatalf("renderTemplate() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.want != "" && got != tc.want {
				t.Errorf("renderTemplate() = %q, want %q", got, tc.want)
			}
			if tc.contains != "" && !strings.Contains(got, tc.contains) {
				t.Errorf("renderTemplate() = %q, want it to contain %q", got, tc.contains)
			}
		})
	}
}

func TestServiceTemplateHasNoSystemDirectives(t *testing.T) {
	unit, err := renderTemplate(serviceTemplate, serviceData{BinaryPath: "/b", Home: "/h", EnvFile: "/e"})
	if err != nil {
		t.Fatalf("renderTemplate() unexpected error: %v", err)
	}

	for _, forbidden := range []string{"User=", "Group=", "multi-user.target"} {
		if strings.Contains(unit, forbidden) {
			t.Errorf("user unit must not contain %q", forbidden)
		}
	}
	if !strings.Contains(unit, "WantedBy=default.target") {
		t.Error("user unit must be wanted by default.target")
	}
}

func TestResolveBinaryPath(t *testing.T) {
	tests := []struct {
		name     string
		exe      func() (string, error)
		eval     func(string) (string, error)
		want     string
		wantErr  string
		wantOKay bool
	}{
		{
			name:     "success",
			exe:      func() (string, error) { return "/usr/local/bin/arc", nil },
			eval:     func(p string) (string, error) { return "/opt/arc/arc", nil },
			want:     "/opt/arc/arc",
			wantOKay: true,
		},
		{
			name:    "executable lookup fails",
			exe:     func() (string, error) { return "", errStub },
			eval:    func(p string) (string, error) { return p, nil },
			wantErr: "determining binary path",
		},
		{
			name:    "symlink resolution fails",
			exe:     func() (string, error) { return "/usr/local/bin/arc", nil },
			eval:    func(string) (string, error) { return "", errStub },
			wantErr: "resolving binary path",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubDaemonDeps(t)
			osExecutable = tc.exe
			evalSymlinks = tc.eval

			got, err := resolveBinaryPath()
			if tc.wantOKay {
				if err != nil {
					t.Fatalf("resolveBinaryPath() unexpected error: %v", err)
				}
				if got != tc.want {
					t.Errorf("resolveBinaryPath() = %q, want %q", got, tc.want)
				}
				return
			}
			if err == nil {
				t.Fatal("resolveBinaryPath() expected error, got nil")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %v, want it to contain %q", err, tc.wantErr)
			}
		})
	}
}

func TestLogPath(t *testing.T) {
	tests := []struct {
		name string
		home func() (string, error)
		want func(string) string
	}{
		{
			name: "uses user state directory",
			home: nil,
			want: LogFilePath,
		},
		{
			name: "falls back to legacy path",
			home: func() (string, error) { return "", errStub },
			want: func(string) string { return legacyLogFile },
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			home := stubDaemonDeps(t)
			if tc.home != nil {
				userHomeDir = tc.home
			}

			if got, want := LogPath(), tc.want(home); got != want {
				t.Errorf("LogPath() = %q, want %q", got, want)
			}
		})
	}
}
