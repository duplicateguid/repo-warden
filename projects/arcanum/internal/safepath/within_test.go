package safepath

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestWithin(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root, link := filepath.Join(base, "repo"), filepath.Join(base, "link")
	file := filepath.Join(root, "docs", "a b$(x).md")
	secret := filepath.Join(base, "repo-secret")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Dir(file), 0o755))
	must(os.WriteFile(file, nil, 0o600))
	must(os.WriteFile(secret, nil, 0o600))
	must(os.Symlink(root, link))
	must(os.Symlink(secret, filepath.Join(root, "leak")))
	must(os.Symlink(base, filepath.Join(root, "up")))
	must(os.Symlink("docs", filepath.Join(root, "inner")))

	const inDocs = "docs/a b$(x).md"
	tests := []struct {
		name, root, path, want string
		wantErr                error
	}{
		{name: "the root", root: root, want: root},
		{name: "a file", root: root, path: inDocs, want: file},
		{name: "a directory", root: root, path: "docs", want: filepath.Dir(file)},
		{name: "dots that stay inside", root: root, path: "docs/../" + inDocs, want: file},
		{name: "a link that stays inside", root: root, path: "inner", want: filepath.Dir(file)},
		{name: "absolute", root: root, path: file, want: file},
		{name: "absolute, below a linked root", root: link, path: filepath.Join(link, inDocs), want: file},
		{name: "absolute, as the linked root resolves", root: link, path: file, want: file},
		{name: "a parent", root: root, path: "../repo-secret", wantErr: ErrOutside},
		{name: "a parent that does not exist", root: root, path: "../nothing", wantErr: ErrOutside},
		{name: "absolute, outside", root: root, path: secret, wantErr: ErrOutside},
		{name: "absolute, outside through dots", root: root, path: root + "/../repo-secret", wantErr: ErrOutside},
		{name: "a link to a file outside", root: root, path: "leak", wantErr: ErrOutside},
		{name: "through a link to a directory outside", root: root, path: "up/repo-secret", wantErr: ErrOutside},
		{name: "missing", root: root, path: "nothing", wantErr: fs.ErrNotExist},
		{name: "a missing root", root: filepath.Join(base, "gone"), wantErr: fs.ErrNotExist},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Within(tt.root, tt.path)
			if got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("Within(%q) = %q, %v, want %q, %v", tt.path, got, err, tt.want, tt.wantErr)
			}
		})
	}
}
