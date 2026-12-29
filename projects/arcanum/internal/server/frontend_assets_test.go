package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/config"
)

const (
	testIndex  = "<html><head></head><body>index</body></html>"
	testScript = "console.log('plain')"
	testBrotli = "brotli bytes"
	testGzip   = "gzip bytes"
	hashedPath = "/assets/app-Ab1_-xyZ.js"
)

func testAssets() fstest.MapFS {
	return fstest.MapFS{
		"index.html":                 {Data: []byte(testIndex)},
		"favicon.ico":                {Data: []byte("icon")},
		"assets/app-Ab1_-xyZ.js":     {Data: []byte(testScript)},
		"assets/app-Ab1_-xyZ.js.br":  {Data: []byte(testBrotli)},
		"assets/app-Ab1_-xyZ.js.gz":  {Data: []byte(testGzip)},
		"assets/gz-12345678.css":     {Data: []byte("body{}")},
		"assets/gz-12345678.css.gz":  {Data: []byte(testGzip)},
		"assets/font-12345678.woff2": {Data: []byte("font")},
		"assets/unhashed.js":         {Data: []byte("unhashed")},
	}
}

func TestServeFrontendAssets(t *testing.T) {
	old := frontendFS
	t.Cleanup(func() { frontendFS = old })
	frontendFS = testAssets()
	r := chi.NewRouter()
	(&Server{}).serveFrontend(r)

	const jsType = "text/javascript; charset=utf-8"
	tests := []struct {
		name, path, accept         string
		body, encoding, cache      string
		vary, contentType, noCache string
	}{
		{name: "brotli first", path: hashedPath, accept: "gzip, deflate, br", body: testBrotli, encoding: "br", cache: cacheControlImmutable, vary: headerAcceptEncoding, contentType: jsType},
		{name: "gzip only", path: hashedPath, accept: "gzip", body: testGzip, encoding: "gzip", cache: cacheControlImmutable, vary: headerAcceptEncoding, contentType: jsType},
		{name: "brotli refused", path: hashedPath, accept: "br;q=0, gzip;q=0.5", body: testGzip, encoding: "gzip", cache: cacheControlImmutable, vary: headerAcceptEncoding, contentType: jsType},
		{name: "no encoding", path: hashedPath, body: testScript, cache: cacheControlImmutable, vary: headerAcceptEncoding, contentType: jsType},
		{name: "no brotli copy", path: "/assets/gz-12345678.css", accept: "br, gzip", body: testGzip, encoding: "gzip", cache: cacheControlImmutable, vary: headerAcceptEncoding, contentType: "text/css; charset=utf-8"},
		{name: "no copy", path: "/assets/font-12345678.woff2", accept: "br", body: "font", cache: cacheControlImmutable, contentType: "font/woff2"},
		{name: "unhashed asset", path: "/assets/unhashed.js", accept: "br", body: "unhashed", contentType: jsType},
		{name: "public file", path: "/favicon.ico", accept: "br", body: "icon"},
		{name: "index", path: "/", accept: "br", body: testIndex, cache: cacheControlNoStore},
		{name: "index by name", path: "/index.html", accept: "br", body: testIndex, cache: cacheControlNoStore},
		{name: "deep link", path: "/settings", accept: "br", body: testIndex, cache: cacheControlNoStore},
		{name: "missing hashed asset", path: "/assets/gone-12345678.js", accept: "br", body: testIndex, cache: cacheControlNoStore},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := newLocalRequest(http.MethodGet, tc.path, nil)
			req.Header.Set(headerAcceptEncoding, tc.accept)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
			}
			if got := w.Body.String(); got != tc.body {
				t.Errorf("body = %q, want %q", got, tc.body)
			}
			for header, want := range map[string]string{
				headerContentEncoding: tc.encoding,
				headerCacheControl:    tc.cache,
				headerVary:            tc.vary,
			} {
				if got := w.Header().Get(header); got != want {
					t.Errorf("%s = %q, want %q", header, got, want)
				}
			}
			if got := w.Header().Get(headerContentType); tc.contentType != "" && got != tc.contentType {
				t.Errorf("%s = %q, want %q", headerContentType, got, tc.contentType)
			}
		})
	}
}

// The files a page loads are public and the API is not: serving them
// differently must not move either across the auth middleware.
func TestFrontendAssetsAndAuth(t *testing.T) {
	old := frontendFS
	t.Cleanup(func() { frontendFS = old })
	frontendFS = testAssets()
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil }, WithTestAuthToken("secret"))
	t.Cleanup(func() { srv.Close() })
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	tests := []struct {
		path string
		want int
	}{
		{path: hashedPath, want: http.StatusOK},
		{path: "/", want: http.StatusOK},
		{path: "/api/repos", want: http.StatusUnauthorized},
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			resp, err := http.Get(ts.URL + tc.path)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = resp.Body.Close() })
			if resp.StatusCode != tc.want {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.want)
			}
		})
	}
}
