package instructions

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// printsLists is a stand-in for the playbook's install script that prints
// $HOME/list, and notes a run that is not a dry one.
const printsLists = `[ "$2" = --dry-run ] || echo ran >> "$HOME/ran"
cat "$HOME/list"`

// numbered is a dry run of count lines that starts with first.
func numbered(first string, count int) string {
	lines := []string{first}
	for n := 2; n <= count; n++ {
		lines = append(lines, "link "+strconv.Itoa(n))
	}
	return strings.Join(lines, "\n") + "\n"
}

// All that the dry run prints is compared, also what the user was not shown.
func TestInstallComparesTheWholeDryRun(t *testing.T) {
	const long = maxInstallLines + 50
	wide := strings.Repeat("x", maxInstallLine)
	tests := []struct{ name, before, after, want string }{
		{"a line before those shown", numbered("one", long), numbered("other", long), errPreviewOutdated.Error()},
		{"one more line before those shown", numbered("one", long), "new\n" + numbered("one", long), errPreviewOutdated.Error()},
		{"the end of a line that was cut", wide + "one\n", wide + "two\n", errPreviewOutdated.Error()},
		{"grown past the limit", "one\n", strings.Repeat("x", maxDryRunBytes+1), errDryRunTooLong.Error()},
		{"nothing", numbered("one", long), numbered("one", long), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newInstallFixture(t)
			f.python()
			f.opts.Playbooks = []string{f.checkout(printsLists)}
			f.file("list", tt.before)
			if preview := f.preview(playbookID); preview.Error != "" {
				t.Fatalf("preview error = %q", preview.Error)
			}
			f.file("list", tt.after)
			f.start(playbookID)
			install := f.end(playbookID)
			_, err := os.Stat(filepath.Join(f.home, "ran"))
			if tt.want == "" {
				if err != nil {
					t.Errorf("not run: %v, %q", err, install.Error)
				}
				return
			}
			if install.State != SetupFailed || install.Error != tt.want {
				t.Errorf("state = %s, error = %q, want %q", install.State, install.Error, tt.want)
			}
			if !os.IsNotExist(err) {
				t.Errorf("the script was run: %v", err)
			}
		})
	}
}

func TestPreviewOfALongDryRun(t *testing.T) {
	tests := []struct {
		name, list  string
		lines       int
		first, want string
	}{
		{"all shown", numbered("one", maxInstallLines), maxInstallLines, "one", ""},
		{"lines left out", numbered("one", maxInstallLines+3), maxInstallLines + 1, "[lines left out before these: 3]", ""},
		{"at the limit", strings.Repeat("x\n", maxDryRunBytes/2), maxInstallLines + 1, "[lines left out before these: 524088]", ""},
		{"over it", strings.Repeat("x\n", maxDryRunBytes/2) + "x", maxInstallLines + 1, "[lines left out before these: 524089]", errDryRunTooLong.Error()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newInstallFixture(t)
			f.python()
			f.opts.Playbooks = []string{f.checkout(printsLists)}
			f.file("list", tt.list)
			preview := f.preview(playbookID)
			if len(preview.Output) != tt.lines || preview.Output[0] != tt.first || preview.Error != tt.want {
				t.Errorf("%d lines, the first %q, error %q", len(preview.Output), preview.Output[0], preview.Error)
			}
			_, err := f.installer.Install(f.host, f.opts, playbookID)
			if refused := err != nil; refused != (tt.want != "") {
				t.Errorf("install = %v", err)
			}
		})
	}
}

// A dry run whose output was closed on something it left running is refused,
// at the preview and at the install: only a part of it was read.
func TestDryRunThatLeavesSomethingRunning(t *testing.T) {
	// The child outlasts any wait, and is stopped with the group.
	const lingers = `[ "$2" = --dry-run ] || echo ran >> "$HOME/ran"
echo first
[ ! -f "$HOME/linger" ] || { (sleep 60; cat "$HOME/list") & }
exit 0`
	tests := []struct {
		name      string
		atPreview bool
	}{
		{"at the preview", true},
		{"at the install", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newInstallFixture(t)
			f.python()
			f.opts.Playbooks = []string{f.checkout(lingers)}
			if tt.atPreview {
				f.file("linger", "")
				preview := f.preview(playbookID)
				if preview.Error != errDryRunCut.Error() || strings.Join(preview.Output, "|") != "first" {
					t.Errorf("error = %q, output = %q", preview.Error, preview.Output)
				}
				if _, err := f.installer.Install(f.host, f.opts, playbookID); !errors.Is(err, ErrNotPreviewed) {
					t.Errorf("install = %v", err)
				}
			} else {
				if preview := f.preview(playbookID); preview.Error != "" {
					t.Fatalf("preview error = %q", preview.Error)
				}
				f.file("linger", "")
				f.start(playbookID)
				if install := f.end(playbookID); install.State != SetupFailed || install.Error != errDryRunCut.Error() {
					t.Errorf("state = %s, error = %q", install.State, install.Error)
				}
			}
			if _, err := os.Stat(filepath.Join(f.home, "ran")); !os.IsNotExist(err) {
				t.Errorf("the script was run: %v", err)
			}
		})
	}
}
