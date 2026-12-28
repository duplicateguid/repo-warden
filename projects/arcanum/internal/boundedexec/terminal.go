package boundedexec

import (
	"os"
	"sync"
)

// HasTerminal reports whether this process has a controlling terminal, on which
// a command it starts may ask the user something, such as ssh for a passphrase.
// The service has none. Leave KillGroup out for such a command when it is true:
// the command would lose the terminal.
func HasTerminal() bool { return hasTerminal() }

var hasTerminal = sync.OnceValue(func() bool {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return false
	}
	_ = tty.Close()
	return true
})
