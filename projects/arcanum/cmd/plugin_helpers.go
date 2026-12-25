package cmd

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/plugin"
)

// configurePlugins hands the plugin package what it needs from the application.
// It must run before plugins are discovered.
func configurePlugins() {
	plugin.SetHostVersion(Version)
	plugin.SetWarnLogger(pluginWarnLogger(os.Stderr))
}

// registerRunes configures the plugin package and adds a command to root for
// each installed rune.
func registerRunes(root *cobra.Command, runesDir string) {
	configurePlugins()
	plugin.DiscoverAndRegister(root, runesDir, runeExecutionEnv)
}

// pluginWarnLogger writes a plugin warning and its key/value pairs to w.
func pluginWarnLogger(w io.Writer) func(string, ...any) {
	return func(msg string, keyvals ...any) {
		var b strings.Builder
		b.WriteString("warning: " + msg)
		for i := 0; i+1 < len(keyvals); i += 2 {
			fmt.Fprintf(&b, " %v=%v", keyvals[i], keyvals[i+1])
		}
		_, _ = fmt.Fprintln(w, b.String())
	}
}

// confirmRemoval asks before deleting a plugin of the given kind. Anything but an
// answer starting with "y", including end of input, declines and says so.
func confirmRemoval(cmd *cobra.Command, kind, name string) (bool, error) {
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Remove %s %q? [y/N] ", kind, name)
	answer, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	if err != nil && err != io.EOF {
		return false, fmt.Errorf("reading confirmation: %w", err)
	}
	if strings.HasPrefix(strings.TrimSpace(strings.ToLower(answer)), "y") {
		return true, nil
	}
	_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Aborted.")
	return false, nil
}
