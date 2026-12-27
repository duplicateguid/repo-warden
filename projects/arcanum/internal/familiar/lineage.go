package familiar

// Lineage says which session started another session or a subagent worktree.
// Claude records it in two places, neither a documented interface:
//
//   - the desktop app keeps <account>/<org>/local_<id>.json per session, naming
//     the session's own cliSessionId and the local_ id of the one that started
//     it (spawnedFrom.sessionId);
//   - the CLI keeps <project>/<session id>/subagents/agent-<id>.meta.json for
//     each subagent, and a subagent's worktree is .claude/worktrees/agent-<id>.
//
// Those files also hold prompts and settings. Only the ids named above and the
// session's title are decoded from the desktop records, and a subagent record
// is never opened: its path is all that is needed. Anything missing, unreadable or in an unexpected
// shape is left out, which yields no parent rather than an error.

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	recordPrefix     = "local_"
	subagentsDirName = "subagents"
	agentPrefix      = "agent-"
	agentMetaExt     = ".meta.json"
	// maxRecordSize bounds the read of a desktop record. Real ones reach about
	// 100 KiB, and a longer file is cut short, so it fails to parse.
	maxRecordSize = 8 << 20
)

// lineageIDPattern is the shape of the session and agent ids accepted from a
// file or directory name.
var lineageIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)

// LineageDirs are the only directories lineage is read from. An empty one is
// not read.
type LineageDirs struct {
	// DesktopSessions is the desktop app's claude-code-sessions directory.
	DesktopSessions string
	// Projects is the CLI's projects directory.
	Projects string
}

// DefaultLineageDirs returns where the desktop app and the CLI keep the records.
// A directory whose location cannot be told is left empty.
func DefaultLineageDirs() LineageDirs {
	var dirs LineageDirs
	if config, err := os.UserConfigDir(); err == nil {
		dirs.DesktopSessions = filepath.Join(config, "Claude", "claude-code-sessions")
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs.Projects = filepath.Join(home, ".claude", "projects")
	}
	return dirs
}

// Lineage is what the records said when they were read. All ids are CLI
// session ids, except the keys of agents. The zero value knows nothing.
type Lineage struct {
	// parents maps a session to the one that started it.
	parents map[string]string
	// agents maps "agent-<id>" to the session that started the subagent.
	agents map[string]string
	// current maps an earlier id of a desktop session to its present one.
	current map[string]string
	// titles maps a session that started another to its desktop title.
	titles map[string]string
}

// ReadLineage reads the records in dirs.
func ReadLineage(dirs LineageDirs) Lineage {
	l := Lineage{parents: map[string]string{}, agents: map[string]string{}, current: map[string]string{}, titles: map[string]string{}}
	l.readDesktop(dirs.DesktopSessions)
	l.readAgents(dirs.Projects)
	l.dropUnusedTitles()
	return l
}

// dropUnusedTitles keeps the titles of the sessions that started something.
func (l *Lineage) dropUnusedTitles() {
	used := map[string]bool{}
	for _, links := range []map[string]string{l.parents, l.agents} {
		for _, id := range links {
			used[l.presentID(id)] = true
		}
	}
	maps.DeleteFunc(l.titles, func(id, _ string) bool { return !used[id] })
}

// Equal reports whether two reads found the same.
func (l Lineage) Equal(o Lineage) bool {
	return maps.Equal(l.parents, o.parents) && maps.Equal(l.agents, o.agents) &&
		maps.Equal(l.current, o.current) && maps.Equal(l.titles, o.titles)
}

// Annotate sets the parent of each row that has a known one. A parent that is a
// listed session is named by Parent, and its live name is the one shown.
// Otherwise ParentName is set to its desktop title or, without one, to what
// name returns for it, and nothing is set when both are empty. name may be nil.
func (l Lineage) Annotate(resp *ListResponse, name func(sessionID string) string) {
	listed := map[string]bool{}
	for _, rows := range [][]Familiar{resp.Rows, resp.Unattached} {
		for _, row := range rows {
			if row.Session != nil {
				listed[row.Session.ID] = true
			}
		}
	}
	for _, rows := range [][]Familiar{resp.Rows, resp.Unattached} {
		for i := range rows {
			l.annotateRow(&rows[i], listed, name)
		}
	}
}

func (l Lineage) annotateRow(row *Familiar, listed map[string]bool, name func(string) string) {
	parent := l.parentOf(*row)
	switch {
	case parent == "":
	case listed[parent]:
		row.Parent = parent
	case l.titles[parent] != "":
		row.ParentName = l.titles[parent]
	case name != nil:
		row.ParentName = name(parent)
	}
}

// parentOf is the session that started the row's session or, failing that, the
// subagent whose worktree the row is in. It is "" when unknown, and never the
// row's own session.
func (l Lineage) parentOf(row Familiar) string {
	var self, parent string
	if row.Session != nil {
		self = l.presentID(row.Session.ID)
		parent = l.presentID(l.parents[self])
	}
	if parent == "" || parent == self {
		parent = l.presentID(l.agents[agentWorktree(row)])
	}
	if parent == self {
		return ""
	}
	return parent
}

// presentID is the id a session goes by now.
func (l Lineage) presentID(id string) string {
	if present, ok := l.current[id]; ok {
		return present
	}
	return id
}

// agentWorktree is the name of the row's worktree when it is a subagent's, a
// direct child of .claude/worktrees named agent-<id>, and "" otherwise.
func agentWorktree(row Familiar) string {
	if row.Worktree == nil {
		return ""
	}
	path := filepath.Clean(row.Worktree.Path)
	name := filepath.Base(path)
	if !strings.HasPrefix(name, agentPrefix) ||
		!strings.HasSuffix(filepath.Dir(path), string(filepath.Separator)+claudeWorktreesDir) {
		return ""
	}
	return name
}

// desktopRecord holds the ids and the title read from a desktop session record.
// Nothing else in the file is decoded.
type desktopRecord struct {
	CLISessionID string          `json:"cliSessionId"`
	Title        string          `json:"title"`
	PriorIDs     json.RawMessage `json:"priorCliSessionIds"`
	SpawnedFrom  struct {
		SessionID string `json:"sessionId"`
	} `json:"spawnedFrom"`
}

// readDesktop reads <dir>/<account>/<org>/local_<id>.json.
func (l *Lineage) readDesktop(dir string) {
	records := map[string]desktopRecord{}
	for _, account := range subDirs(dir) {
		for _, org := range subDirs(account) {
			readRecords(org, records)
		}
	}
	// In order, so that two records of one session always give the same title.
	for _, id := range slices.Sorted(maps.Keys(records)) {
		record := records[id]
		l.addRecord(record, records[record.SpawnedFrom.SessionID])
	}
}

// addRecord remembers a session's title and earlier ids and, when the record of
// the one that started it is known, its parent.
func (l *Lineage) addRecord(record, parent desktopRecord) {
	if title := strings.TrimSpace(record.Title); title != "" {
		l.titles[record.CLISessionID] = title
	}
	var prior []string
	// An absent or reshaped list names no earlier ids.
	_ = json.Unmarshal(record.PriorIDs, &prior)
	for _, id := range prior {
		if lineageIDPattern.MatchString(id) && id != record.CLISessionID {
			l.current[id] = record.CLISessionID
		}
	}
	if parent.CLISessionID != "" {
		l.parents[record.CLISessionID] = parent.CLISessionID
	}
}

// readRecords adds the records of one organisation's directory, keyed by their
// local_ id. A record without a usable cliSessionId is left out.
func readRecords(dir string, records map[string]desktopRecord) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		id, isRecord := strings.CutSuffix(entry.Name(), entryExt)
		if !isRecord || !strings.HasPrefix(id, recordPrefix) || !hostSessionPattern.MatchString(id) || !entry.Type().IsRegular() {
			continue
		}
		record, ok := readRecord(filepath.Join(dir, entry.Name()))
		if ok && lineageIDPattern.MatchString(record.CLISessionID) {
			records[id] = record
		}
	}
}

func readRecord(path string) (desktopRecord, bool) {
	f, err := os.Open(path)
	if err != nil {
		return desktopRecord{}, false
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxRecordSize))
	if err != nil {
		return desktopRecord{}, false
	}
	var record desktopRecord
	var typeErr *json.UnmarshalTypeError
	if err := json.Unmarshal(data, &record); err != nil && !errors.As(err, &typeErr) {
		return desktopRecord{}, false
	}
	return record, true
}

// readAgents indexes <dir>/<project>/<session id>/subagents/agent-<id>.meta.json
// by file name. An agent recorded under two sessions has no known parent.
func (l *Lineage) readAgents(dir string) {
	ambiguous := map[string]bool{}
	for _, project := range subDirs(dir) {
		for _, session := range subDirs(project) {
			id := filepath.Base(session)
			if !lineageIDPattern.MatchString(id) {
				continue
			}
			l.addAgents(filepath.Join(session, subagentsDirName), id, ambiguous)
		}
	}
	for agent := range ambiguous {
		delete(l.agents, agent)
	}
}

func (l *Lineage) addAgents(dir, session string, ambiguous map[string]bool) {
	// Not followed when it is a link, which could lead anywhere.
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		agent, ok := agentOf(entry)
		if !ok {
			continue
		}
		if known, seen := l.agents[agent]; seen && known != session {
			ambiguous[agent] = true
		}
		l.agents[agent] = session
	}
}

// agentOf is the "agent-<id>" a subagent record is for.
func agentOf(entry fs.DirEntry) (string, bool) {
	agent, ok := strings.CutSuffix(entry.Name(), agentMetaExt)
	return agent, ok && entry.Type().IsRegular() &&
		strings.HasPrefix(agent, agentPrefix) && lineageIDPattern.MatchString(agent)
}

// subDirs are the directories directly inside dir, links not included.
func subDirs(dir string) []string {
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, filepath.Join(dir, entry.Name()))
		}
	}
	return dirs
}
