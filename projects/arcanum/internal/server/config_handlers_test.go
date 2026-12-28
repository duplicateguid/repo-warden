package server

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
)

func TestHandleGetConfig(t *testing.T) {
	cfg := &config.Config{
		ServerPort:  8420,
		ScanRoots:   []string{"/root1"},
		Repos:       []config.RepoEntry{{Path: "/repo/a"}},
		PinnedRepos: []string{"/repo/a"},
	}
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/config")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	var result map[string]any
	decodeJSON(t, resp, &result)

	if int(result["server_port"].(float64)) != 8420 {
		t.Fatalf("want server_port 8420, got %v", result["server_port"])
	}
	roots := result["scan_roots"].([]any)
	if len(roots) != 1 || roots[0].(string) != "/root1" {
		t.Fatalf("unexpected scan_roots: %v", roots)
	}
	pinned := result["pinned_repos"].([]any)
	if len(pinned) != 1 || pinned[0].(string) != "/repo/a" {
		t.Fatalf("unexpected pinned_repos: %v", pinned)
	}
}

func TestHandleUpdateConfig_Success(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420}
	var savedCfg *config.Config
	saver := func(c *config.Config) error {
		savedCfg = c
		return nil
	}
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, saver)
	defer ts.Close()

	body := `{"server_port": 9999, "pinned_repos": ["a"]}`
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	var result map[string]any
	decodeJSON(t, resp, &result)
	if int(result["server_port"].(float64)) != 9999 {
		t.Fatalf("want server_port 9999, got %v", result["server_port"])
	}
	if savedCfg == nil {
		t.Fatal("saver was not called")
	}
	if savedCfg.ServerPort != 9999 {
		t.Fatalf("saved config port = %d, want 9999", savedCfg.ServerPort)
	}
	if len(savedCfg.PinnedRepos) != 1 || savedCfg.PinnedRepos[0] != "a" {
		t.Fatalf("saved pinned_repos = %v, want [a]", savedCfg.PinnedRepos)
	}
}

func TestHandleUpdateConfig_InvalidJSON(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420}
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, nil)
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/config", strings.NewReader("{invalid"))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", resp.StatusCode)
	}
}

func TestHandleUpdateConfig_SaveError(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420}
	saver := func(*config.Config) error { return errors.New("disk full") }
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, saver)
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/config", strings.NewReader(`{"server_port":1234}`))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d", resp.StatusCode)
	}

	var body map[string]string
	decodeJSON(t, resp, &body)
	if body[jsonKeyError] != errSaveFailed {
		t.Fatalf("want error %q, got %q", errSaveFailed, body[jsonKeyError])
	}
}

func TestHandleUpdateConfig_TerminalEmulator(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420}
	var savedCfg *config.Config
	saver := func(c *config.Config) error {
		savedCfg = c
		return nil
	}
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, saver)
	defer ts.Close()

	body := `{"terminal_emulator":"alacritty","refresh_interval":60,"repos":[{"path":"/a"}],"scan_roots":["/b"]}`
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	if savedCfg == nil {
		t.Fatal("saver was not called")
	}
	if savedCfg.TerminalEmulator != "alacritty" {
		t.Fatalf("want terminal_emulator=alacritty, got %q", savedCfg.TerminalEmulator)
	}
	if savedCfg.RefreshInterval != 60 {
		t.Fatalf("want refresh_interval=60, got %d", savedCfg.RefreshInterval)
	}
}

func TestHandleUpdateConfig_ThemePersistence(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420, Theme: config.DefaultTheme}
	var savedCfg *config.Config
	saver := func(c *config.Config) error {
		savedCfg = c
		return nil
	}
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, saver)
	defer ts.Close()

	body := `{"theme":"synthwave"}`
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	if savedCfg == nil {
		t.Fatal("saver was not called")
	}
	if savedCfg.Theme != "synthwave" {
		t.Fatalf("want theme=synthwave, got %q", savedCfg.Theme)
	}

	// Verify GET returns the updated theme.
	getResp, err := http.Get(ts.URL + "/api/config")
	if err != nil {
		t.Fatal(err)
	}
	defer getResp.Body.Close()

	var result map[string]any
	decodeJSON(t, getResp, &result)
	if result["theme"] != "synthwave" {
		t.Fatalf("GET config theme = %v, want synthwave", result["theme"])
	}
}

func TestHandleUpdateConfig_AppearancePersistence(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420, Appearance: config.DefaultAppearance()}
	var savedCfg *config.Config
	saver := func(c *config.Config) error {
		savedCfg = c
		return nil
	}
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, saver)
	defer ts.Close()

	body := `{"appearance":{"ui_font":"inter","ui_font_size":18,"code_font":"fira-code","code_font_size":14,"terminal_font":"cascadia-code","terminal_font_size":15,"sidebar_icon_size":"large","workspace_width":"extra-wide"}}`
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	if savedCfg == nil {
		t.Fatal("saver was not called")
	}
	want := config.AppearanceConfig{
		UIFont:           "inter",
		UIFontSize:       18,
		CodeFont:         "fira-code",
		CodeFontSize:     14,
		TerminalFont:     "cascadia-code",
		TerminalFontSize: 15,
		SidebarIconSize:  "large",
		WorkspaceWidth:   "extra-wide",
		// The request names no skin, so the stored one is kept.
		Skin: config.SkinTarot,
	}
	if savedCfg.Appearance != want {
		t.Fatalf("want appearance=%+v, got %+v", want, savedCfg.Appearance)
	}
}

func TestHandleUpdateConfig_SkinPersistence(t *testing.T) {
	const unlistedSkin = "star-chart-2"
	tests := []struct {
		name string
		body string
		want string
	}{
		{"skin", `{"appearance":{"skin":"tarot"}}`, config.SkinTarot},
		{"skin outranks card style", `{"appearance":{"skin":"tarot","card_style":"ledger"}}`, config.SkinTarot},
		{"older client sends card style", `{"appearance":{"card_style":"tarot"}}`, config.SkinTarot},
		{"neither keeps the stored skin", `{"appearance":{"density":"compact"}}`, config.SkinLedger},
		{"unlisted kept", `{"appearance":{"skin":"` + unlistedSkin + `"}}`, unlistedSkin},
		{"malformed normalised", `{"appearance":{"skin":"Not A Skin"}}`, config.DefaultSkin},
		{"unrelated update", `{"theme":"synthwave"}`, config.SkinLedger},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A config written before skins, whose card_style must not outrank an update.
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte("appearance:\n  card_style: ledger\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			cfg, err := config.LoadFrom(path)
			if err != nil {
				t.Fatal(err)
			}
			saver := func(c *config.Config) error { return config.SaveTo(c, path) }
			ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, saver)
			defer ts.Close()

			req, err := http.NewRequest(http.MethodPut, ts.URL+"/api/config", strings.NewReader(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("want 200, got %d", resp.StatusCode)
			}
			saved, err := config.LoadFrom(path)
			if err != nil {
				t.Fatal(err)
			}
			if saved.Appearance.Skin != tt.want {
				t.Fatalf("want skin=%q, got %q", tt.want, saved.Appearance.Skin)
			}
		})
	}
}

func TestHandleUpdateConfig_PRLayoutPersistence(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"valid a", `{"pr_layout":"a"}`, "a"},
		{"valid b", `{"pr_layout":"b"}`, "b"},
		{"valid c", `{"pr_layout":"c"}`, "c"},
		{"valid current", `{"pr_layout":"current"}`, "current"},
		{"unknown normalised", `{"pr_layout":"bogus"}`, config.DefaultPRLayout},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.Config{ServerPort: 8420, PRLayout: config.DefaultPRLayout}
			var savedCfg *config.Config
			saver := func(c *config.Config) error {
				savedCfg = c
				return nil
			}
			ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, saver)
			defer ts.Close()

			req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/config", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("want 200, got %d", resp.StatusCode)
			}
			if savedCfg == nil {
				t.Fatal("saver was not called")
			}
			if savedCfg.PRLayout != tt.want {
				t.Fatalf("want pr_layout=%q, got %q", tt.want, savedCfg.PRLayout)
			}

			getResp, err := http.Get(ts.URL + "/api/config")
			if err != nil {
				t.Fatal(err)
			}
			defer getResp.Body.Close()

			var result map[string]any
			decodeJSON(t, getResp, &result)
			if result["pr_layout"] != tt.want {
				t.Fatalf("GET config pr_layout = %v, want %q", result["pr_layout"], tt.want)
			}
		})
	}
}
