//go:build !unix

package plugin

// lockDir does nothing where advisory directory locks are unavailable.
func lockDir(string) (func(), error) {
	return func() {}, nil
}
