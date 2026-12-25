package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"udit.ca/arcanum/internal/config"
)

const assetBody = "served"

// writeAssetAspect creates an aspect with a visible file, a hidden one, and
// links leading to the hidden file and out of the aspect.
func writeAssetAspect(t *testing.T, dir string) {
	t.Helper()
	outside := filepath.Join(t.TempDir(), "secret")
	for path, content := range map[string]string{
		filepath.Join(dir, "aspect.yaml"):       "apiVersion: arcanum.dev/v1\nname: assets\nversion: 1.0.0\nshortDescription: test\ntype: theme\n",
		filepath.Join(dir, "web", "index.html"): assetBody,
		filepath.Join(dir, ".git", "config"):    "token",
		outside:                                 "secret",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{"escape": outside, "alias": ".git/config"} {
		if err := os.Symlink(target, filepath.Join(dir, link)); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}
}

func TestHandleAspectAsset(t *testing.T) {
	root := t.TempDir()
	writeAssetAspect(t, filepath.Join(root, "assets"))
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), root))
	t.Cleanup(srv.Close)

	tests := []struct {
		name  string
		asset string
		want  int
	}{
		{name: "file", asset: "web/index.html", want: http.StatusOK},
		{name: "hidden directory", asset: ".git/config", want: http.StatusNotFound},
		{name: "link to hidden file", asset: "alias", want: http.StatusNotFound},
		{name: "link outside", asset: "escape", want: http.StatusNotFound},
		{name: "directory", asset: "web", want: http.StatusNotFound},
		{name: "missing", asset: "nope", want: http.StatusNotFound},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := newLocalRequest(http.MethodGet, "/api/aspects/assets/assets/"+tc.asset, nil)
			rec := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.want, rec.Body.String())
			}
			if tc.want == http.StatusOK && rec.Body.String() != assetBody {
				t.Errorf("body = %q", rec.Body.String())
			}
		})
	}
}
