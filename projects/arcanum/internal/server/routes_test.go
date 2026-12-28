package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/auth"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

func TestCORSMiddleware(t *testing.T) {
	t.Setenv(auth.DevOriginEnv, testDevOrigin)
	cfg := &config.Config{}
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, nil)
	defer ts.Close()

	viteOrigin := testDevOrigin

	// OPTIONS preflight with allowed origin
	req, _ := http.NewRequest(http.MethodOptions, ts.URL+"/api/repos", nil)
	req.Header.Set("Origin", viteOrigin)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("OPTIONS: want 204, got %d", resp.StatusCode)
	}
	if v := resp.Header.Get("Access-Control-Allow-Origin"); v != viteOrigin {
		t.Fatalf("want ACAO %q, got %q", viteOrigin, v)
	}
	if resp.Header.Get("Access-Control-Allow-Methods") == "" {
		t.Fatal("want ACAM header to be set")
	}

	// Regular GET with allowed origin also has CORS
	req2, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/config", nil)
	req2.Header.Set("Origin", viteOrigin)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()

	if v := resp2.Header.Get("Access-Control-Allow-Origin"); v != viteOrigin {
		t.Fatalf("GET: want ACAO %q, got %q", viteOrigin, v)
	}

	// Request without matching origin should not get CORS headers
	req3, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/config", nil)
	req3.Header.Set("Origin", "http://evil.example.com")
	resp3, err := http.DefaultClient.Do(req3)
	if err != nil {
		t.Fatal(err)
	}
	resp3.Body.Close()

	if v := resp3.Header.Get("Access-Control-Allow-Origin"); v != "" {
		t.Fatalf("disallowed origin: want empty ACAO, got %q", v)
	}
}

// encodeURIComponent mirrors the JavaScript function the frontend uses to build
// repository URLs. It escapes a strictly larger set than url.PathEscape:
// "@", "&", "+", ";", "=", "$" and "," are legal in a path segment but escaped
// here, and it is precisely those that yield a non-canonical URL.RawPath.
func encodeURIComponent(s string) string {
	const unreserved = "-_.!~*'()"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlnum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if isAlnum || strings.IndexByte(unreserved, c) >= 0 {
			_ = b.WriteByte(c)
			continue
		}
		_, _ = fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}

// An endpoint-level guard for the URL round-trip: a repository whose path holds
// a character encodeURIComponent escapes must still route. Without a
// URL-invariant ID the client sends "…foo%40bar…"; because "@" is legal in a
// path segment that escape is non-canonical, so Go keeps it in URL.RawPath,
// chi routes on the escaped form, and findRepoByID compares it against the
// unescaped stored ID and 404s.
func TestRepoEndpointRoutesPathsWithReservedCharacters(t *testing.T) {
	paths := []string{
		`C:\src\foo@bar`,
		`/home/user/a&b+c`,
		`/home/user/x=1;y=2$z,w`,
	}

	for _, repoPath := range paths {
		t.Run(repoPath, func(t *testing.T) {
			id := git.PathToID(repoPath)

			saved := git.DefaultRunner()
			git.SetRunner(&mockRunner{
				run: func(string, ...string) (string, error) { return "", nil },
			})
			t.Cleanup(func() { git.SetRunner(saved) })

			cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
			ts := newTestServer(cfg, &mockGit{
				getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
			}, &mockScanner{}, nil)
			defer ts.Close()

			// The frontend builds the URL with encodeURIComponent, so the test
			// must too: that is exactly the step a non-invariant ID breaks.
			resp, err := http.Post(ts.URL+"/api/repos/"+encodeURIComponent(id)+"/refresh-branches", mimeApplicationJSON, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("POST /api/repos/%s/refresh-branches = %d, want 200", id, resp.StatusCode)
			}
		})
	}
}
