package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/repolabel"
)

const (
	labelRepoPath = "/home/user/observatory"
	labelWatcher  = "the watcher"
	labelBuilder  = "The Builder"
)

func newLabelTestServer(t *testing.T, saver ConfigSaver) (*config.Config, string) {
	t.Helper()
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: labelRepoPath}, {Path: "/home/user/other"}}}
	if saver == nil {
		saver = func(*config.Config) error { return nil }
	}
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, saver, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	return cfg, newHTTPTestServer(t, srv).URL
}

func stubLabelRunner(t *testing.T, reply string, err error) {
	t.Helper()
	prev := repoLabelRunner
	repoLabelRunner = func(context.Context, agentcli.CLI, string, string) (string, error) { return reply, err }
	t.Cleanup(func() { repoLabelRunner = prev })
}

func labelRequest(t *testing.T, method, url, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func labelURL(base, id, suffix string) string {
	return base + "/api/repos/" + id + "/label" + suffix
}

func TestHandleUpdateRepoLabel(t *testing.T) {
	id := git.PathToID(labelRepoPath)
	tests := []struct {
		name       string
		id         string
		body       string
		start      config.RepoLabel
		wantStatus int
		want       config.RepoLabel
	}{
		{name: "sets a custom label, cleaned", id: id, body: `{"custom":"  The   Watcher "}`, wantStatus: http.StatusOK, want: config.RepoLabel{Custom: "The Watcher"}},
		{name: "an absent field is left alone", id: id, body: `{"custom":"mine"}`, start: config.RepoLabel{Suggested: labelBuilder}, wantStatus: http.StatusOK, want: config.RepoLabel{Custom: "mine", Suggested: labelBuilder}},
		{name: "an empty string clears", id: id, body: `{"custom":"","suggested":""}`, start: config.RepoLabel{Custom: labelWatcher, Suggested: labelBuilder}, wantStatus: http.StatusOK},
		{name: "unknown repo", id: "nope", body: `{}`, wantStatus: http.StatusNotFound},
		{name: "malformed body", id: id, body: `{`, wantStatus: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, base := newLabelTestServer(t, nil)
			cfg.SetRepoLabel(labelRepoPath, tt.start)

			resp := labelRequest(t, http.MethodPut, labelURL(base, tt.id, ""), tt.body)
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tt.wantStatus)
			}
			if tt.wantStatus != http.StatusOK {
				return
			}
			var got config.RepoLabel
			decodeJSON(t, resp, &got)
			if got != tt.want || cfg.RepoLabel(labelRepoPath) != tt.want {
				t.Errorf("label = %+v (stored %+v), want %+v", got, cfg.RepoLabel(labelRepoPath), tt.want)
			}
		})
	}
}

func TestHandleUpdateRepoLabel_SaveFailureKeepsTheOldLabel(t *testing.T) {
	cfg, base := newLabelTestServer(t, func(*config.Config) error { return errors.New("disk full") })
	cfg.SetRepoLabel(labelRepoPath, config.RepoLabel{Custom: labelWatcher})

	resp := labelRequest(t, http.MethodPut, labelURL(base, git.PathToID(labelRepoPath), ""), `{"custom":"new"}`)
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusInternalServerError)
	}
	if got := cfg.RepoLabel(labelRepoPath).Custom; got != labelWatcher {
		t.Errorf("custom label = %q after a failed save, want %q", got, labelWatcher)
	}
}

func TestHandleSuggestRepoLabel(t *testing.T) {
	id := git.PathToID(labelRepoPath)
	tests := []struct {
		name       string
		id         string
		reply      string
		runErr     error
		wantStatus int
		want       config.RepoLabel
	}{
		{name: "stores the suggestion beside the custom label", id: id, reply: "\"The Builder.\"", wantStatus: http.StatusOK, want: config.RepoLabel{Custom: labelWatcher, Suggested: labelBuilder}},
		{name: "unusable reply", id: id, reply: "I am sorry, but I cannot do that for you.", wantStatus: http.StatusBadGateway, want: config.RepoLabel{Custom: labelWatcher}},
		{name: "CLI failure", id: id, runErr: errors.New("claude: command not found"), wantStatus: http.StatusBadGateway, want: config.RepoLabel{Custom: labelWatcher}},
		{name: "unknown repo", id: "nope", wantStatus: http.StatusNotFound, want: config.RepoLabel{Custom: labelWatcher}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, base := newLabelTestServer(t, nil)
			cfg.SetRepoLabel(labelRepoPath, config.RepoLabel{Custom: labelWatcher})
			stubLabelRunner(t, tt.reply, tt.runErr)

			resp := labelRequest(t, http.MethodPost, labelURL(base, tt.id, "/suggest"), "")
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tt.wantStatus)
			}
			if got := cfg.RepoLabel(labelRepoPath); got != tt.want {
				t.Errorf("stored label = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestHandleSuggestRepoLabel_ReportsWhyItFailed(t *testing.T) {
	_, base := newLabelTestServer(t, nil)
	stubLabelRunner(t, "", nil)

	resp := labelRequest(t, http.MethodPost, labelURL(base, git.PathToID(labelRepoPath), "/suggest"), "")
	var body map[string]string
	decodeJSON(t, resp, &body)
	if body["error"] != repolabel.ErrUnusable.Error() {
		t.Errorf("error = %q, want %q", body["error"], repolabel.ErrUnusable.Error())
	}
}

func TestHandleListRepoLabels(t *testing.T) {
	cfg, base := newLabelTestServer(t, nil)
	cfg.SetRepoLabel(labelRepoPath, config.RepoLabel{Suggested: labelBuilder})
	cfg.SetRepoLabel("/home/user/untracked", config.RepoLabel{Custom: "gone"})

	resp := labelRequest(t, http.MethodGet, base+"/api/repo-labels", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var got map[string]config.RepoLabel
	decodeJSON(t, resp, &got)
	if len(got) != 1 || got[git.PathToID(labelRepoPath)].Suggested != labelBuilder {
		t.Errorf("labels = %+v, want only the tracked repo's label", got)
	}
}
