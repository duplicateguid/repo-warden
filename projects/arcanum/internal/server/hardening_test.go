package server

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

const (
	testLANHost    = "192.168.1.10:8420"
	healthEndpoint = "/api/health"
)

func serveHost(srv *Server, host, origin string) *httptest.ResponseRecorder {
	req := newLocalRequest(http.MethodGet, healthEndpoint, nil)
	req.Host = host
	if origin != "" {
		req.Header.Set(headerOrigin, origin)
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

func TestServer_ListenAddressReachesHostCheck(t *testing.T) {
	tests := []struct {
		listen string
		want   int
	}{
		{"0.0.0.0", http.StatusOK},
		{"192.168.1.10", http.StatusOK},
		{"127.0.0.1", http.StatusMisdirectedRequest},
	}
	for _, tc := range tests {
		t.Run(tc.listen, func(t *testing.T) {
			srv := testServerWithRepos(t, &config.Config{ListenAddress: tc.listen})
			if got := serveHost(srv, testLANHost, "").Code; got != tc.want {
				t.Errorf("status = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestServer_HostsPinned(t *testing.T) {
	for pinned, want := range map[bool]int{true: http.StatusOK, false: http.StatusMisdirectedRequest} {
		t.Run(fmt.Sprintf("pinned=%v", pinned), func(t *testing.T) {
			srv := testServerWithRepos(t, &config.Config{})
			WithHostsPinned(pinned)(srv)
			srv.setupRoutes()
			if got := serveHost(srv, "arcanum", "").Code; got != want {
				t.Errorf("status = %d, want %d", got, want)
			}
		})
	}
}

func TestServer_NullOriginIgnored(t *testing.T) {
	const null = "null"
	srv := testServerWithRepos(t, &config.Config{})
	var log bytes.Buffer
	srv.logWriter = &log
	WithAllowedOrigins([]string{null})(srv)
	srv.setupRoutes()

	rec := serveHost(srv, "localhost", null)
	if got := rec.Header().Get(headerACAO); got != "" {
		t.Errorf("%s = %q, want none", headerACAO, got)
	}
	if got := strings.Count(log.String(), "allowed_origins"); got != 1 {
		t.Errorf("warnings = %d, log %q", got, log.String())
	}
	req := newLocalRequest(http.MethodGet, "/ws/notifications", nil)
	req.Header.Set(headerOrigin, null)
	if srv.wsUpgrader.CheckOrigin(req) {
		t.Error("the terminal WebSocket accepts the null origin")
	}
}

func TestServer_CORSVary(t *testing.T) {
	const configured = "https://dash.example.com"
	tests := []struct {
		name    string
		origins []string
		origin  string
		want    string
	}{
		{"allowed", []string{configured}, configured, headerOrigin},
		{"refused", []string{configured}, testOtherOrigin, headerOrigin},
		{"no origin sent", []string{configured}, "", headerOrigin},
		{"nothing configured", nil, testOtherOrigin, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
			req := newLocalRequest(http.MethodGet, "/", nil)
			if tc.origin != "" {
				req.Header.Set(headerOrigin, tc.origin)
			}
			rec := httptest.NewRecorder()
			corsMiddleware(tc.origins, "")(next).ServeHTTP(rec, req)
			if got := rec.Header().Get("Vary"); got != tc.want {
				t.Errorf("Vary = %q, want %q", got, tc.want)
			}
		})
	}
}

// diskBackedServer is a test server whose config lives in a real file, saved and
// reloaded the way the daemon does it.
func diskBackedServer(t *testing.T) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	cfg := &config.Config{Theme: "rose-pine", Repos: []config.RepoEntry{{Path: t.TempDir()}}}
	if err := config.SaveTo(cfg, path); err != nil {
		t.Fatal(err)
	}
	srv := testServerWithRepos(t, cfg)
	srv.save = func(c *config.Config) error { return config.SaveTo(c, path) }
	srv.cfgSource = newConfigSource(
		func() (*config.Config, error) { return config.ReloadFrom(path) },
		func() time.Time {
			info, err := os.Stat(path)
			if err != nil {
				return time.Time{}
			}
			return info.ModTime()
		})
	return srv, path
}

func TestConfigReload_BlankFileKeepsLiveConfig(t *testing.T) {
	for name, contents := range map[string]string{"empty": "", "whitespace": "\n  \n"} {
		t.Run(name, func(t *testing.T) {
			srv, path := diskBackedServer(t)
			if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
				t.Fatal(err)
			}
			later := time.Now().Add(time.Hour)
			if err := os.Chtimes(path, later, later); err != nil {
				t.Fatal(err)
			}

			srv.reloadConfigIfChanged()

			if srv.cfg.Theme != "rose-pine" || len(srv.cfg.Repos) != 1 {
				t.Errorf("live config replaced: theme %q, repos %v", srv.cfg.Theme, srv.cfg.Repos)
			}
		})
	}
}

func TestUpdateConfig_FailedWriteRollsBack(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write to a read-only directory")
	}
	srv, path := diskBackedServer(t)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(path)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	if err := srv.updateConfig(func() { srv.cfg.Theme = "synthwave" }); err == nil {
		t.Fatal("save into a read-only directory succeeded")
	}
	if srv.cfg.Theme != "rose-pine" {
		t.Errorf("theme = %q, want the change rolled back", srv.cfg.Theme)
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(before, after) {
		t.Errorf("file changed by a failed save: %q, %v", after, err)
	}
}

// Every handler that reads the config must do so under cfgMu; -race reports the
// ones that do not.
func TestConfigReadersDuringWrites(t *testing.T) {
	repo := t.TempDir()
	srv := testServerWithRepos(t, &config.Config{Repos: []config.RepoEntry{{Path: repo}}})
	body := fmt.Sprintf(`{"repos":[%q],"refresh_interval":5,"pr_cache_ttl_minutes":5}`, repo)

	reads := []struct{ method, target string }{
		{http.MethodGet, "/api/repos"},
		{http.MethodGet, "/api/repos/" + git.PathToID(repo) + "/status"},
		{http.MethodGet, "/api/refresh-status"},
		{http.MethodGet, "/api/prs"},
		{http.MethodGet, "/api/cluster/charts"},
	}
	srv.prCache = []prItem{}
	srv.prCacheTime = time.Now()

	var wg sync.WaitGroup
	run := func(fn func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				fn()
			}
		}()
	}
	run(func() { requireStatus(t, serveRecorder(srv, http.MethodPut, "/api/config", body), http.StatusOK) })
	for _, read := range reads {
		run(func() { _ = serveRecorder(srv, read.method, read.target, "") })
	}
	run(func() { _ = srv.RepoPaths() })
	wg.Wait()
}
