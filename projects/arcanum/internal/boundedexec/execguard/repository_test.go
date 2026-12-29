package execguard

import (
	"maps"
	"testing"
)

// moduleRoot is the Go module, seen from this package.
const moduleRoot = "../../.."

// Reasons that more than one exempt file has.
const (
	unmoved         = "a short command without input that still has to be moved to boundedexec"
	unmovedDeadline = "has a deadline of its own, but still has to be moved to boundedexec"
	sudoPrompt      = "interactive: sudo asks for a password, and waits for as long as the user takes"
)

// mustNotBeBounded are the files whose commands boundedexec would break.
var mustNotBeBounded = map[string]string{
	"cmd/daemon.go":                      "tail -f follows the log until the user ends it",
	"cmd/open_url.go":                    "the browser opener is not waited for, and outlives arc",
	"cmd/update.go":                      "runs the updated arc in place of this one, for as long as it takes",
	"internal/docserver/docserver.go":    "hugo serves until the user stops it, long after the request that started it",
	"internal/plugin/executor.go":        "a rune is the user's own command, and runs in the foreground until it or the user ends it",
	"internal/server/terminal_window.go": "a terminal window has to outlive the request that opened it",
	"internal/terminal/pty_unix.go":      "the shell of a browser terminal lives as long as its session",
	"internal/testenv/testenv.go":        "test set-up: boundedexec's own tests import this package, so it cannot import boundedexec",
	"internal/tls/bootstrap.go":          sudoPrompt,
	"internal/tls/trust.go":              sudoPrompt,
	"internal/tls/trust_unix.go":         sudoPrompt,
}

// stillToBeMoved are the files that only wait to be converted. Converting one
// changes what it does, so each takes a change of its own.
var stillToBeMoved = map[string]string{
	"internal/cantrip/executor.go":    unmovedDeadline,
	"internal/cantrip/template.go":    unmovedDeadline,
	"internal/copilotmodels/acp.go":   unmovedDeadline,
	"internal/daemon/daemon.go":       unmoved,
	"internal/daemon/migrate.go":      unmoved,
	"internal/golemstats/gol.go":      unmovedDeadline,
	"internal/repolabel/repolabel.go": unmovedDeadline,
	"internal/shellenv/shellenv.go":   unmoved,
	"internal/tls/generate.go":        unmoved,
	"internal/tls/trust_windows.go":   unmoved,
}

func TestNoFileReachesForExecDirectly(t *testing.T) {
	exempt := maps.Clone(mustNotBeBounded)
	maps.Copy(exempt, stillToBeMoved)
	Check(t, moduleRoot, exempt)
}
