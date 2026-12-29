// Package docserver runs one `hugo serve` at a time for a repository's docs
// directory, as a child process that never outlives arc.
//
// Entry points: NewManager, Manager.Start, Manager.Stop and HasDocs.
package docserver

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
)

// Status is where the docs server is in its life.
type Status string

// The states a docs server moves through.
const (
	StatusStopped  Status = "stopped"
	StatusStarting Status = "starting"
	StatusRunning  Status = "running"
	StatusFailed   Status = "failed"
)

const (
	docsDirName   = "docs"
	defaultBinary = "hugo"
	schemeHTTP    = "http:"
	exitedMessage = "hugo exited"
)

// ErrNoDocs is returned when a repository has no Hugo site under docs/.
var ErrNoDocs = errors.New("no Hugo site found in docs/")

// siteMarkers are the files or directories that make docs/ a Hugo site.
var siteMarkers = []string{
	"hugo.toml", "hugo.yaml", "hugo.yml", "hugo.json",
	"config.toml", "config.yaml", "config.yml", "config.json",
	filepath.Join("config", "_default"),
}

// urlPattern matches the line hugo prints once the site is being served.
var urlPattern = regexp.MustCompile(`Web Server is available at (\S+)`)

// State describes the docs server. The zero value is not valid; use the
// stopped state of a new Manager.
type State struct {
	RepoID   string `json:"repoId,omitempty"`
	RepoName string `json:"repoName,omitempty"`
	Status   Status `json:"status"`
	URL      string `json:"url,omitempty"`
	Error    string `json:"error,omitempty"`
}

// Manager owns the single docs server. It is safe for concurrent use.
type Manager struct {
	mu     sync.Mutex
	state  State
	cmd    *exec.Cmd
	gen    int // bumped on every start and stop, so a stale watcher cannot write state
	binary string
}

// NewManager returns a Manager with nothing running.
func NewManager() *Manager {
	return &Manager{state: State{Status: StatusStopped}, binary: defaultBinary}
}

// SetBinary overrides the hugo executable, for tests.
func (m *Manager) SetBinary(path string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.binary = path
}

// DocsDir returns the Hugo site directory of a repository, or "" when it has none.
func DocsDir(repoPath string) string {
	dir := filepath.Join(repoPath, docsDirName)
	for _, marker := range siteMarkers {
		if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
			return dir
		}
	}
	return ""
}

// HasDocs reports whether a repository has a Hugo site under docs/.
func HasDocs(repoPath string) bool {
	return DocsDir(repoPath) != ""
}

// State returns the current state.
func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

// Start stops whatever is running and serves the docs of the given
// repository. It returns once hugo has been started, not once it is ready:
// the state moves from starting to running when hugo prints its URL.
func (m *Manager) Start(repoID, repoName, repoPath string, env []string) (State, error) {
	dir := DocsDir(repoPath)
	if dir == "" {
		return m.State(), ErrNoDocs
	}

	m.mu.Lock()
	m.stopLocked()
	m.gen++
	gen := m.gen
	cmd := exec.Command(m.binary, "serve", "--bind", "127.0.0.1") //nolint:gosec // binary is hugo or a test double
	cmd.Dir = dir
	cmd.Env = env
	setChildAttrs(cmd)
	m.cmd = cmd
	m.state = State{RepoID: repoID, RepoName: repoName, Status: StatusStarting}
	m.mu.Unlock()

	started := make(chan error, 1)
	go m.run(gen, cmd, started)
	if err := <-started; err != nil {
		m.finish(gen, err.Error())
		return m.State(), err
	}
	return m.State(), nil
}

// run starts hugo and follows it until it exits. The goroutine stays locked
// to its OS thread for the life of the child: the kernel ties the
// parent-death signal to the thread that forked, so letting that thread go
// would kill hugo early.
func (m *Manager) run(gen int, cmd *exec.Cmd, started chan<- error) {
	runtime.LockOSThread()

	reader, writer := io.Pipe()
	cmd.Stdout = writer
	cmd.Stderr = writer
	if err := cmd.Start(); err != nil {
		started <- err
		return
	}
	started <- nil

	lastLine := make(chan string, 1)
	go func() { lastLine <- m.follow(gen, reader) }()

	_ = cmd.Wait()
	_ = writer.Close()
	m.finish(gen, <-lastLine)
}

// follow reads hugo's output, marks the server running when the URL appears,
// and returns the last non-empty line for use as a failure message.
func (m *Manager) follow(gen int, r io.Reader) string {
	last := ""
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		last = line
		if match := urlPattern.FindStringSubmatch(line); match != nil {
			m.markRunning(gen, normaliseURL(match[1]))
		}
	}
	_, _ = io.Copy(io.Discard, r)
	return last
}

// normaliseURL gives a scheme to the protocol-relative URL some hugo versions print.
func normaliseURL(raw string) string {
	if strings.HasPrefix(raw, "//") {
		return schemeHTTP + raw
	}
	return raw
}

func (m *Manager) markRunning(gen int, url string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if gen != m.gen {
		return
	}
	m.state.Status = StatusRunning
	m.state.URL = url
}

// finish records that hugo exited by itself. A deliberate Stop has already
// moved the generation on, so it never reaches the failed state.
func (m *Manager) finish(gen int, lastLine string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if gen != m.gen {
		return
	}
	if lastLine == "" {
		lastLine = exitedMessage
	}
	m.cmd = nil
	m.state.Status = StatusFailed
	m.state.URL = ""
	m.state.Error = lastLine
}

// Stop ends the running docs server, if any, and returns the stopped state.
func (m *Manager) Stop() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
	return m.state
}

func (m *Manager) stopLocked() {
	m.gen++
	if m.cmd != nil && m.cmd.Process != nil {
		terminate(m.cmd)
	}
	m.cmd = nil
	m.state = State{Status: StatusStopped}
}
