package instructions

import (
	"errors"
	"os"
	"testing"
)

func TestReadAfterSwap(t *testing.T) {
	cases := []struct {
		name string
		swap func(fixture, string) error
		want error
	}{
		{"removed", func(_ fixture, path string) error { return os.Remove(path) }, ErrChanged},
		{"a directory", func(_ fixture, path string) error {
			if err := os.Remove(path); err != nil {
				return err
			}
			return os.Mkdir(path, 0o750)
		}, ErrNotReadable},
		{"a link to another file", func(f fixture, path string) error {
			f.write("other.md", "other")
			if err := os.Remove(path); err != nil {
				return err
			}
			return os.Symlink(f.path("other.md"), path)
		}, ErrChanged},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.write("code/app/CLAUDE.md", "x")
			file := f.file(f.discover(), "code/app/CLAUDE.md")
			if err := tc.swap(f, file.Path()); err != nil {
				t.Fatal(err)
			}
			if _, _, err := file.Read(); !errors.Is(err, tc.want) {
				t.Errorf("Read error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestIsSameFile(t *testing.T) {
	f := newFixture(t)
	f.write("a.md", "a")
	f.write("b.md", "b")
	f.link(f.path("a.md"), "link.md")
	info, err := os.Stat(f.path("a.md"))
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]bool{"a.md": true, "b.md": false, "link.md": false, "none.md": false}
	for rel, want := range cases {
		if got := isSameFile(nil, info, f.path(rel)); got != want {
			t.Errorf("isSameFile(%s) = %v", rel, got)
		}
	}
}
