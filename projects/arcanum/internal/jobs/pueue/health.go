package pueue

import (
	"context"
	"os"
)

// Installed returns the version of the installed pueue. It fails with
// ErrNotInstalled without pueue or pueued, and with ErrUnsupportedVersion for
// either outside the supported range. The version of pueue is returned also
// then, if it can be told.
func (c *Client) Installed(ctx context.Context) (string, error) {
	version, err := c.Version(ctx)
	if err != nil {
		return version, err
	}
	_, err = c.versionOf(ctx, daemonName)
	return version, err
}

// Running reports whether the instance's pueued answers. An instance that was
// never set up is not asked, so that pueue is never run without the
// configuration that keeps it from the user's own queue.
func (c *Client) Running(ctx context.Context) bool {
	if _, err := os.Stat(c.paths().config); err != nil {
		return false
	}
	_, err := c.Status(ctx)
	return err == nil
}
