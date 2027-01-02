package proposal

import (
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func (f *fixture) keyAt(rel string) placeKey {
	f.t.Helper()
	info, err := os.Lstat(f.path(rel))
	f.must(err)
	return keyOf(info)
}

func TestWalkResolve(t *testing.T) {
	f := newFixture(t)
	f.write("d/sub/file.md", "x")
	f.write("top.md", "x")
	for at, target := range map[string]string{
		"d/file": "sub/file.md", "d/dir": "sub/", "d/up": "..", "d/abs": f.path("d/sub"), "d/root": "/",
		"d/twice": "dir/../file", "d/self": "self", "d/a": "b", "d/b": "./a", "d/in": "in/more",
		"d/gone": "sub/Gone/./X.md", "d/goneup": "nothing/../file", "d/notdir": "file/x", "d/hop": "gone",
		"d/chain0": "sub/file.md",
	} {
		f.link(target, at)
	}
	// More in a row than the system follows for one path.
	for i := range 100 {
		f.link("chain"+strconv.Itoa(i), "d/chain"+strconv.Itoa(i+1))
	}
	file, sub := f.keyAt("d/sub/file.md"), f.keyAt("d/sub")
	root, err := os.Lstat("/")
	f.must(err)
	errLong := errors.New("leads through too many links")
	tests := []struct {
		rel, dir string
		key      placeKey // one of those returned
		err      error
	}{
		{rel: "file", key: file},
		{rel: "sub/../file", key: file},
		{rel: "dir", key: sub, dir: "d/sub"},
		{rel: "dir/file.md", key: file},
		{rel: "abs", key: sub, dir: "d/sub"},
		{rel: "up", key: f.keyAt("."), dir: "."},
		{rel: "up/top.md", key: f.keyAt("top.md")},
		{rel: "root", key: keyOf(root), dir: "/"},
		{rel: "twice", key: file},
		{rel: "chain100", key: file},
		{rel: "gone", key: sub + "/gone/x.md"},
		{rel: "hop", key: sub + "/gone/x.md"},
		{rel: "nothing", key: f.keyAt("d") + "/nothing"},
		{rel: "goneup", key: file},
		{rel: "nothing/../dir/../gone", key: sub + "/gone/x.md"},
		{rel: "nothing/a/../b", key: f.keyAt("d") + "/nothing/b"},
		{rel: "notdir", err: errNowhere},
		{rel: "self", err: errNowhere},
		{rel: "a", err: errNowhere},
		{rel: "b/x", err: errNowhere},
		{rel: "in", err: errLong},
	}
	for _, tt := range tests {
		t.Run(tt.rel, func(t *testing.T) {
			keys, dir, err := newWalk().resolve(f.path("d"), tt.rel)
			want := tt.dir
			if want != "" && want != "/" {
				want = f.path(tt.dir)
			}
			if tt.key != "" && !slices.Contains(keys, tt.key) || tt.key == "" && keys != nil || dir != want {
				t.Errorf("resolve = %q, %q, want %q, %q", keys, dir, tt.key, want)
			}
			if tt.err == nil && err != nil || tt.err != nil && (err == nil || !strings.Contains(err.Error(), tt.err.Error())) {
				t.Errorf("err = %v, want %v", err, tt.err)
			}
		})
	}
}

func TestWalkStopsAtItsLimit(t *testing.T) {
	f := newFixture(t)
	f.write("d/t/a", "x")
	f.link("a", "d/t/l")
	all := newWalk()
	f.must(all.run(f.path("d"), []string{"t"}))
	used := maxLooks - all.left
	if len(all.reached) != 4 { // each by what it is and by its name
		t.Errorf("reached = %v", all.reached)
	}
	for left := range used {
		w := newWalk()
		w.left = left
		if err := w.run(f.path("d"), []string{"t"}); err == nil {
			t.Errorf("no error after %d looks of %d", left, used)
		}
	}
}

// Each directory is read once, however many links lead to it or back up.
func TestWalkReadsADirectoryOnce(t *testing.T) {
	f := newFixture(t)
	for i := range 30 {
		dir := "d/" + strconv.Itoa(i)
		f.mkdir(dir)
		for j := range 30 {
			f.link("../"+strconv.Itoa(j), dir+"/"+strconv.Itoa(j))
		}
	}
	w := newWalk()
	f.must(w.run(f.home, []string{"d"}))
	if used := maxLooks - w.left; len(w.seen) != 31 || used > 5000 {
		t.Errorf("read %d directories with %d looks", len(w.seen), used)
	}
}

func TestWalkOfWhatIsNotThere(t *testing.T) {
	f := newFixture(t)
	w := newWalk()
	if err := w.run(f.path("nothing"), []string{"t"}); err == nil {
		t.Error("a root that is not there was walked")
	}
	if err := w.follow(f.path("nothing"), "t"); err == nil {
		t.Error("a link was followed from a directory that is not there")
	}
}
