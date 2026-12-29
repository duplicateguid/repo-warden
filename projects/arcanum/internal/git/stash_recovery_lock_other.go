//go:build !unix

package git

// tryLockDir does nothing where there are no advisory locks on directories.
func tryLockDir(string, bool) (release func(), busy bool) {
	return func() {}, false
}
