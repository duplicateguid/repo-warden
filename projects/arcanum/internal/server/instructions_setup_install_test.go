package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/testenv/gitfixture"
)

const (
	playbookPart = "playbook"
	pluginPart   = "claude-md-management"
)

// setupInstallFixture is a server whose setup is looked for in a home of its
// own, with stand-ins for the installers.
type setupInstallFixture struct {
	instructionsFixture
	bin string
}

func newSetupInstallFixture(t *testing.T) setupInstallFixture {
	t.Helper()
	f := setupInstallFixture{newInstructionsFixture(t), t.TempDir()}
	f.server.instructions.setupOptions = func() (instructions.SetupOptions, error) {
		return instructions.SetupOptions{
			Options: instructions.Options{Home: f.home}, Path: f.bin,
			Env: []string{"PATH=/usr/bin:/bin", "HOME=" + f.home},
		}, nil
	}
	return f
}

// trackPlaybook adds a repository with an install script and the origin.
func (f setupInstallFixture) trackPlaybook(t *testing.T, origin string) string {
	t.Helper()
	root := resolvedTempDir(t)
	gitfixture.Git(t, root, "init", "--quiet")
	gitfixture.Git(t, root, "remote", "add", "origin", origin)
	writeInstruction(t, filepath.Join(root, "playbook", "install.py"), `target=${1#--target=}
echo "link rules"
[ "$2" = --dry-run ] && exit 0
mkdir -p "$target/rules"
for rule in async-execution code-quality planning pr-hygiene-and-git-safety todo-discipline; do
  echo "Be brief." > "$target/rules/$rule.md"
done`)
	writeScript(t, filepath.Join(f.bin, "python3"), `shift; exec /bin/sh "$@"`)
	f.server.cfg.Repos = append(f.server.cfg.Repos, config.RepoEntry{Path: root})
	return root
}

// call makes a request about a part, whose response has to have the status, and
// decodes it.
func (f setupInstallFixture) call(t *testing.T, method, part, action, body string, status int, into any) {
	t.Helper()
	w := serveRecorder(f.server, method, setupPath+"/"+part+"/"+action, body)
	requireStatus(t, w, status)
	if err := json.Unmarshal(w.Body.Bytes(), into); err != nil {
		t.Fatal(err)
	}
}

func (f setupInstallFixture) end(t *testing.T, part string) (install instructions.SetupInstall) {
	t.Helper()
	for deadline := time.Now().Add(famWait); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		f.call(t, http.MethodGet, part, "status", "", http.StatusOK, &install)
		if install.State != instructions.SetupRunning {
			return install
		}
	}
	t.Fatal("the install did not end")
	return install
}

func TestInstallPlaybookFromTrackedCheckout(t *testing.T) {
	f := newSetupInstallFixture(t)
	root := f.trackPlaybook(t, "git@github.com:duplicateguid/agentic-dev.git")

	var preview instructions.SetupPreview
	f.call(t, http.MethodPost, playbookPart, "preview", "", http.StatusOK, &preview)
	if preview.Script != filepath.Join(root, "playbook", "install.py") || !slices.Equal(preview.Output, []string{"link rules"}) {
		t.Fatalf("preview = %+v", preview)
	}
	var install instructions.SetupInstall
	f.call(t, http.MethodPost, playbookPart, "install", "", http.StatusAccepted, &install)
	if install = f.end(t, playbookPart); install.State != instructions.SetupSucceeded {
		t.Fatalf("install = %+v", install)
	}

	// The last report has the rules, without a refresh.
	report, err := f.server.currentInstructions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	installed := func(file instructions.File) bool {
		return file.Path() == filepath.Join(f.home, ".claude", "rules", "planning.md")
	}
	if !slices.ContainsFunc(report.Files, installed) {
		t.Error("the report was not built again before the install ended")
	}
}

func TestPlaybookOfAnotherRemoteIsNotRun(t *testing.T) {
	for _, origin := range []string{
		"https://github.com/someone/agentic-dev.git",
		"https://evil.example/github.com/duplicateguid/agentic-dev.git",
	} {
		f := newSetupInstallFixture(t)
		f.trackPlaybook(t, origin)
		for _, action := range []string{"preview", "install"} {
			requireStatus(t, serveRecorder(f.server, http.MethodPost, setupPath+"/playbook/"+action, ""), http.StatusConflict)
		}
	}
}

// Nothing but the id of the row counts, whatever else a request carries.
func TestSetupInstallTakesOnlyTheID(t *testing.T) {
	f := newSetupInstallFixture(t)
	writeScript(t, filepath.Join(f.bin, "claude"), `echo "$@" >> "$HOME/calls"`)
	const body = `{"id":"x","command":"touch pwned","commands":["touch pwned"],"script":"/tmp/x","path":"/tmp"}`
	var preview instructions.SetupPreview
	f.call(t, http.MethodPost, pluginPart, "preview?target=/tmp", body, http.StatusOK, &preview)
	var install instructions.SetupInstall
	f.call(t, http.MethodPost, pluginPart, "install?command=pwned", body, http.StatusAccepted, &install)
	f.end(t, pluginPart)
	calls, err := os.ReadFile(filepath.Join(f.home, "calls"))
	want := "plugin marketplace add anthropics/claude-plugins-official\nplugin install claude-md-management@claude-plugins-official\n"
	if err != nil || string(calls) != want {
		t.Errorf("calls = %q, %v", calls, err)
	}
}

func TestSetupInstallRefusals(t *testing.T) {
	f := newSetupInstallFixture(t)
	writeScript(t, filepath.Join(f.bin, "claude"), "exit 0")
	tests := []struct {
		name, method, path string
		want               int
	}{
		{"preview of nothing known", http.MethodPost, "/nothing/preview", http.StatusNotFound},
		{"install of nothing known", http.MethodPost, "/nothing/install", http.StatusNotFound},
		{"status of nothing known", http.MethodGet, "/nothing/status", http.StatusNotFound},
		{"an encoded path", http.MethodPost, "/..%2Fplaybook/preview", http.StatusNotFound},
		{"a part for the user to install", http.MethodPost, "/pueue/preview", http.StatusConflict},
		{"no preview", http.MethodPost, "/" + pluginPart + "/install", http.StatusConflict},
		{"nothing to cancel", http.MethodDelete, "/" + pluginPart + "/install", http.StatusNotFound},
		{"never installed", http.MethodGet, "/" + pluginPart + "/status", http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(f.server, tt.method, setupPath+tt.path, ""), tt.want)
		})
	}
}

func TestCancelSetupInstall(t *testing.T) {
	f := newSetupInstallFixture(t)
	writeScript(t, filepath.Join(f.bin, "claude"), "exec sleep 30")
	var preview instructions.SetupPreview
	f.call(t, http.MethodPost, pluginPart, "preview", "", http.StatusOK, &preview)
	var install instructions.SetupInstall
	f.call(t, http.MethodPost, pluginPart, "install", "", http.StatusAccepted, &install)
	f.call(t, http.MethodDelete, pluginPart, "install", "", http.StatusAccepted, &install)
	if install = f.end(t, pluginPart); install.State != instructions.SetupStopped {
		t.Errorf("install = %+v", install)
	}
}

func TestSetupInstallAfterTheServerStopped(t *testing.T) {
	f := newSetupInstallFixture(t)
	writeScript(t, filepath.Join(f.bin, "claude"), "exit 0")
	var preview instructions.SetupPreview
	f.call(t, http.MethodPost, pluginPart, "preview", "", http.StatusOK, &preview)
	f.server.Close()
	requireStatus(t, serveRecorder(f.server, http.MethodPost, setupPath+"/"+pluginPart+"/install", ""), http.StatusServiceUnavailable)
}

func TestSetupInstallWithoutAHome(t *testing.T) {
	f := newSetupInstallFixture(t)
	f.server.instructions.setupOptions = func() (instructions.SetupOptions, error) {
		return instructions.SetupOptions{}, os.ErrNotExist
	}
	for _, action := range []string{"preview", "install"} {
		requireStatus(t, serveRecorder(f.server, http.MethodPost, setupPath+"/"+pluginPart+"/"+action, ""), http.StatusInternalServerError)
	}
}
