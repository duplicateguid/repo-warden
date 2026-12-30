package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"udit.ca/arcanum/internal/atomicfile"
	"udit.ca/arcanum/internal/git"
)

const (
	givenUpFilePerm = 0o600
	givenUpDirPerm  = 0o700
)

// givenUpStore keeps the conflicts that no agent is to have again: those that
// an agent did not resolve, or that the user cancelled it on. A scheduled sync
// would otherwise hand the same one over every time. It keeps one for each
// branch, in a file, so that it also holds after a restart.
type givenUpStore struct {
	mu   sync.Mutex
	path string
	logf func(format string, args ...any)
}

// givenUpConflict is what is rebased onto what. A commit to the branch, to the
// branch on origin or to the base makes it another conflict.
type givenUpConflict struct {
	// Tip is where the branch is after a roll back, which the next sync starts
	// from.
	Tip    string `json:"tip"`
	Onto   string `json:"onto"`
	Remote string `json:"remote"`
}

func conflictOf(kept *git.KeptRebase) (key string, conflict givenUpConflict) {
	// An ID has no "/", so the two parts cannot run together.
	return git.PathToID(kept.RepoPath) + "/" + kept.Branch,
		givenUpConflict{Tip: kept.Back, Onto: kept.Onto, Remote: kept.RemoteSHA}
}

// holds reports whether the conflict of the kept rebase was given up.
func (g *givenUpStore) holds(kept *git.KeptRebase) bool {
	key, conflict := conflictOf(kept)
	g.mu.Lock()
	defer g.mu.Unlock()
	noted, ok := g.load()[key]
	return ok && noted == conflict
}

// add notes the conflict of the kept rebase.
func (g *givenUpStore) add(kept *git.KeptRebase) {
	key, conflict := conflictOf(kept)
	g.mu.Lock()
	defer g.mu.Unlock()
	conflicts := g.load()
	conflicts[key] = conflict
	g.save(conflicts)
}

// remove forgets what was noted of the branch of the kept rebase.
func (g *givenUpStore) remove(kept *git.KeptRebase) {
	key, _ := conflictOf(kept)
	g.mu.Lock()
	defer g.mu.Unlock()
	conflicts := g.load()
	if _, ok := conflicts[key]; !ok {
		return
	}
	delete(conflicts, key)
	g.save(conflicts)
}

// load returns the noted conflicts. A file that cannot be parsed is set aside.
func (g *givenUpStore) load() map[string]givenUpConflict {
	conflicts := map[string]givenUpConflict{}
	data, err := os.ReadFile(g.path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			g.logf("reading the conflicts that were given up: %v", err)
		}
		return conflicts
	}
	if err := json.Unmarshal(data, &conflicts); err != nil {
		aside, asideErr := atomicfile.SetAside(g.path, time.Now(), givenUpFilePerm)
		g.logf("the conflicts that were given up cannot be read; moved to %s: %v", aside, errors.Join(err, asideErr))
		return map[string]givenUpConflict{}
	}
	return conflicts
}

// save writes the conflicts. One that is not saved can be handed over once
// more.
func (g *givenUpStore) save(conflicts map[string]givenUpConflict) {
	data, err := json.Marshal(conflicts)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(g.path), givenUpDirPerm)
	}
	if err == nil {
		err = atomicfile.Write(g.path, data, givenUpFilePerm)
	}
	if err != nil {
		g.logf("saving the conflicts that were given up: %v", err)
	}
}
