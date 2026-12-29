package security

import (
	"context"
	"errors"
)

// errRestarting is why a scan or a fix ended with the service. The user sees it
// after the restart.
var errRestarting = errors.New("interrupted by service restart")

// cancelled is what to record for a scan that ctx ended: what, and the reason
// if the user did not ask for it.
func cancelled(ctx context.Context, what string) string {
	if errors.Is(context.Cause(ctx), errRestarting) {
		return what + ": " + errRestarting.Error()
	}
	return what
}
