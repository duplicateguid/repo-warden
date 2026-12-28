package server

import (
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/config"
)

func TestServeFrontend_NoFS(t *testing.T) {
	saved := frontendFS
	frontendFS = nil
	t.Cleanup(func() { frontendFS = saved })

	cfg := &config.Config{}
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(bodyBytes), "Arcanum Dashboard") {
		t.Fatal("expected fallback HTML containing 'Arcanum Dashboard'")
	}
}

func TestServeFrontend_WithFS(t *testing.T) {
	saved := frontendFS
	frontendFS = fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<html><body>Embedded App</body></html>")},
	}
	t.Cleanup(func() { frontendFS = saved })

	cfg := &config.Config{}
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(bodyBytes), "Embedded App") {
		t.Fatalf("want embedded content, got %q", string(bodyBytes))
	}
}

func TestServeIndexWithTokenBranches(t *testing.T) {
	old := frontendFS
	defer func() { frontendFS = old }()
	tests := []struct {
		name  string
		fsys  fs.FS
		token string
		want  int
		text  string
	}{
		{name: "missing index", fsys: fstest.MapFS{}, want: http.StatusInternalServerError, text: "index.html not found"},
		{name: "injects token", fsys: fstest.MapFS{"index.html": {Data: []byte("<html><head></head><body></body></html>")}}, token: "tok", want: http.StatusOK, text: `arc-auth-token`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			frontendFS = tc.fsys
			srv := &Server{authToken: tc.token}
			w := httptest.NewRecorder()
			srv.serveIndexWithToken(w)
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d", w.Code, tc.want)
			}
			if !strings.Contains(w.Body.String(), tc.text) {
				t.Fatalf("body = %q, want %q", w.Body.String(), tc.text)
			}
			if got := w.Header().Get(headerCacheControl); tc.want == http.StatusOK && got != cacheControlNoStore {
				t.Fatalf("Cache-Control = %q, want %q", got, cacheControlNoStore)
			}
		})
	}
}

func TestServeFrontendBranches(t *testing.T) {
	old := frontendFS
	defer func() { frontendFS = old }()
	frontendFS = fstest.MapFS{
		"index.html": {Data: []byte("<html><head></head><body>index</body></html>")},
		"app.js":     {Data: []byte("console.log('ok')")},
	}
	srv := &Server{}
	r := chi.NewRouter()
	srv.serveFrontend(r)
	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "asset", path: "/app.js", want: "console.log"},
		{name: "fallback", path: "/missing/route", want: "index"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := newLocalRequest(http.MethodGet, tc.path, nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
			}
			if !strings.Contains(w.Body.String(), tc.want) {
				t.Fatalf("body = %q, want %q", w.Body.String(), tc.want)
			}
		})
	}
}

// Deep links use path segments that do not correspond to embedded files. The
// SPA fallback must also handle percent-encoded separators without allowing a
// path to escape the embedded filesystem.
func TestServeFrontendServesDeepLinks(t *testing.T) {
	old := frontendFS
	defer func() { frontendFS = old }()
	frontendFS = fstest.MapFS{
		"index.html":    {Data: []byte("<html><head></head><body>index</body></html>")},
		"assets/app.js": {Data: []byte("console.log('ok')")},
	}
	srv := &Server{}
	r := chi.NewRouter()
	srv.serveFrontend(r)

	tests := []struct {
		name string
		path string
	}{
		{name: "repository root", path: "/repos/example"},
		{name: "repository tab", path: "/repos/example/security"},
		{name: "settings", path: "/settings"},
		// The decoded path escapes the embedded
		// tree, so it must fall through to index.html rather than read a file.
		//
		// The target is the JS asset, deliberately, not index.html. Traversing to
		// index.html proves nothing — a successful escape and a correct SPA
		// fallback both return that same file, so the assertions below would pass
		// either way and the case could never fail. Escaping to app.js instead
		// returns JavaScript, which fails both the body and the content-type
		// assertion, so the case can only pass because the escape was refused.
		{name: "a traversal attempt", path: "/repos/example/..%2F..%2Fassets%2Fapp.js"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := newLocalRequest(http.MethodGet, tc.path, nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
			}
			if !strings.Contains(w.Body.String(), "index") {
				t.Fatalf("body = %q, want the SPA index", w.Body.String())
			}
			if ct := w.Header().Get(headerContentType); !strings.HasPrefix(ct, "text/html") {
				t.Fatalf("content type = %q, want text/html", ct)
			}
		})
	}

	// Proves the traversal case above is not vacuous. The escape target has to
	// be a file that, if the lookup DID escape, would fail the assertions in the
	// loop — otherwise the case passes whether or not the escape was refused,
	// which is what it did when it traversed to index.html. Serving the asset
	// directly shows it exists and answers with JavaScript, not the SPA index.
	t.Run("the traversal target is a real, different file", func(t *testing.T) {
		req := newLocalRequest(http.MethodGet, "/assets/app.js", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
		}
		if body := w.Body.String(); !strings.Contains(body, "console.log") {
			t.Fatalf("body = %q, want the asset served directly", body)
		}
		if strings.Contains(w.Body.String(), "index") {
			t.Fatal("the escape target is indistinguishable from the SPA index")
		}
	})
}
