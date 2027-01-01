package pass

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	privatePerm = 0o700
	secretPerm  = 0o600

	copilotConfigName = "config.json"
	maxCopilotConfig  = 1 << 20
)

// workdir is a private directory for one run of a CLI, with an empty directory to
// run it in and one that Copilot has for its home.
type workdir struct{ root, cwd, home string }

func newWorkdir() (workdir, error) {
	root, err := os.MkdirTemp("", "arcanum-pass-")
	if err != nil {
		return workdir{}, err
	}
	w := workdir{root: root, cwd: filepath.Join(root, "cwd"), home: filepath.Join(root, "home")}
	for _, dir := range []string{w.cwd, w.home} {
		if err := os.Mkdir(dir, privatePerm); err != nil {
			w.remove()
			return workdir{}, err
		}
	}
	return w, nil
}

func (w workdir) remove() { _ = os.RemoveAll(w.root) }

// copilotSignIn is who is signed in to Copilot. The token itself is in the
// system's keyring, where Copilot looks it up by these names.
type copilotSignIn struct {
	Last  *copilotUser  `json:"lastLoggedInUser,omitempty"`
	Users []copilotUser `json:"loggedInUsers,omitempty"`
}

type copilotUser struct {
	Host  string `json:"host"`
	Login string `json:"login"`
	Kind  string `json:"kind,omitempty"`
}

// signIn tells a Copilot that runs with w.home who the user is, from the config in
// the user's own directory, and nothing else of that: no token, server, plugin or
// trusted directory. Without it Copilot can still have a token from the
// environment, and says so itself if it has neither.
func (w workdir) signIn(copilotDir string) error {
	var who copilotSignIn
	if json.Unmarshal(readCopilotConfig(filepath.Join(copilotDir, copilotConfigName)), &who) != nil || len(who.Users) == 0 && who.Last == nil {
		return nil
	}
	data, err := json.Marshal(who)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(w.home, copilotConfigName), data, secretPerm)
}

// readCopilotConfig returns the config without the comment lines that Copilot puts
// at its top, or nothing.
func readCopilotConfig(path string) []byte {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxCopilotConfig))
	if err != nil {
		return nil
	}
	var config strings.Builder
	for line := range strings.Lines(string(data)) {
		if !strings.HasPrefix(strings.TrimSpace(line), "//") {
			config.WriteString(line)
		}
	}
	return []byte(config.String())
}
