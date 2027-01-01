package proposal

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"unicode/utf8"
)

// placeKey stands for a file or a directory, however a path to it is spelled: by
// what the file system knows it as. What is not there has the key of the nearest
// directory above it with the names below that as foldName has them.
type placeKey string

func keyOf(info fs.FileInfo) placeKey {
	stat := info.Sys().(*syscall.Stat_t) // what the os package has on every Unix
	return placeKey(fmt.Sprintf("%d:%d", stat.Dev, stat.Ino))
}

func (k placeKey) below(name string) placeKey { return k + placeKey(separator+foldName(name)) }

// Two names of which neither is there can be one to the file system although
// foldName tells them apart, as two Unicode forms of a letter are. That takes a name
// that is not ASCII. So such a name of a link counts as every missing name of its
// directory, and such a name of a file as every one that a link leads to there.
// The two keys for that end in separators. Only a name of which foldName leaves
// nothing has such a one from below, which at worst refuses more.

// missing is the key for any link that leads to a missing name in the directory k.
func (k placeKey) missing() placeKey { return k + "/" }

// missingOdd is the key for one that leads to a missing name that is not ASCII.
func (k placeKey) missingOdd() placeKey { return k + "//" }

func isASCII(name string) bool {
	return !slices.ContainsFunc([]byte(name), func(b byte) bool { return b >= utf8.RuneSelf })
}

// keysOfLinkToMissing are the keys for a link to names, one in the other, below the
// directory with the key, where the first is missing.
func keysOfLinkToMissing(key placeKey, names []string) []placeKey {
	var keys []placeKey
	for _, name := range names {
		keys = append(keys, key.missing())
		if !isASCII(name) {
			return append(keys, key.missingOdd())
		}
		key = key.below(name)
	}
	return append(keys, key)
}

// keysOfMissingFile are the keys by which a link can lead to a file that is missing,
// or to a directory above it that is, besides those from keysFrom.
func keysOfMissingFile(key placeKey, names []string) []placeKey {
	var keys []placeKey
	for _, name := range names {
		keys = append(keys, key.missingOdd())
		if !isASCII(name) {
			keys = append(keys, key.missing())
		}
		key = key.below(name)
	}
	return keys
}

// keysAbove are the keys of the file real, which has no links in its path, and of
// every directory above it. Each also has those that a link made before it was
// there, or one that spells it in another way, can have for it.
func keysAbove(real string) ([]placeKey, error) {
	var keys []placeKey
	var rest []string // the names below path
	for path := real; ; path = filepath.Dir(path) {
		info, err := os.Lstat(path)
		if ignoreMissing(err) != nil {
			return nil, err
		}
		if err == nil {
			if len(keys) == 0 {
				keys = keysOfMissingFile(keyOf(info), rest)
			}
			keys = append(keys, keysFrom(info, rest)...)
		}
		if path == filepath.Dir(path) {
			return keys, nil
		}
		rest = slices.Insert(rest, 0, filepath.Base(path))
	}
}

// keysFrom are the keys of the directory that info describes, and of each of the
// names below it, which are one in the other.
func keysFrom(info fs.FileInfo, names []string) []placeKey {
	key := keyOf(info)
	keys := []placeKey{key}
	for _, name := range names {
		key = key.below(name)
		keys = append(keys, key)
	}
	return keys
}
