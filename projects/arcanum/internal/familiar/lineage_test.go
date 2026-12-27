package familiar

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/git"
)

const (
	linParent    = "aaaaaaaa-0000-0000-0000-000000000001"
	linChild     = "bbbbbbbb-0000-0000-0000-000000000002"
	linOld       = "cccccccc-0000-0000-0000-000000000003"
	linAgent     = "agent-a0123456789"
	linHostPar   = "local_parent"
	linHostChild = "local_child"
	linTree      = "/srv/demo/app/.claude/worktrees/" + linAgent
	linName      = "demo parent"
)

// linWrite writes a file under dir, making its directories.
func linWrite(t *testing.T, dir, rel, content string) {
	t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func linDirs(t *testing.T) LineageDirs {
	t.Helper()
	return LineageDirs{DesktopSessions: t.TempDir(), Projects: t.TempDir()}
}

func linRecord(t *testing.T, dirs LineageDirs, host, content string) {
	t.Helper()
	linWrite(t, dirs.DesktopSessions, filepath.Join("account", "org", host+".json"), content)
}

func linMeta(t *testing.T, dirs LineageDirs, session string) {
	t.Helper()
	// Not JSON: the record must never be opened.
	linWrite(t, dirs.Projects, filepath.Join("-srv-demo-app", session, "subagents", linAgent+".meta.json"), "not read")
}

func linSessionRow(id, worktree string) Familiar {
	row := Familiar{ID: id, Session: &Session{ID: id}}
	if worktree != "" {
		row.Worktree = &git.WorktreeInfo{Path: worktree}
	}
	return row
}

func linTreeRow(path string) Familiar {
	return Familiar{ID: "repo:" + path, Worktree: &git.WorktreeInfo{Path: path}}
}

const (
	linParentRecord = `{"cliSessionId":"` + linParent + `","title":"secret title","spawnSeed":"secret prompt"}`
	linChildRecord  = `{"cliSessionId":"` + linChild + `","spawnedFrom":{"sessionId":"` + linHostPar + `","title":"secret"}}`
)

func TestLineageDesktop(t *testing.T) {
	tests := []struct {
		name          string
		parent, child string
		want          string
	}{
		{"spawned", linParentRecord, linChildRecord, linParent},
		{"not spawned", linParentRecord, `{"cliSessionId":"` + linChild + `"}`, ""},
		{"parent record missing", "", linChildRecord, ""},
		{"parent unparsable", "{", linChildRecord, ""},
		{"parent without cli id", `{"title":"x"}`, linChildRecord, ""},
		{"parent cli id reshaped", `{"cliSessionId":{"id":"x"}}`, linChildRecord, ""},
		{"parent cli id not an id", `{"cliSessionId":"../x"}`, linChildRecord, ""},
		{"child unparsable", linParentRecord, "nope", ""},
		{"child truncated", linParentRecord, linChildRecord[:40], ""},
		{"spawnedFrom reshaped", linParentRecord, `{"cliSessionId":"` + linChild + `","spawnedFrom":"` + linHostPar + `"}`, ""},
		{"spawned by itself", linParentRecord, `{"cliSessionId":"` + linChild + `","spawnedFrom":{"sessionId":"` + linHostChild + `"}}`, ""},
		{"too large", linParentRecord, linChildRecord[:len(linChildRecord)-1] + `,"x":"` + strings.Repeat("x", maxRecordSize) + `"}`, ""},
		{"other fields reshaped", linParentRecord, linChildRecord[:len(linChildRecord)-1] + `,"priorCliSessionIds":7}`, linParent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dirs := linDirs(t)
			if tt.parent != "" {
				linRecord(t, dirs, linHostPar, tt.parent)
			}
			linRecord(t, dirs, linHostChild, tt.child)
			resp := ListResponse{Rows: []Familiar{linSessionRow(linParent, "")}, Unattached: []Familiar{linSessionRow(linChild, "")}}
			ReadLineage(dirs).Annotate(&resp, nil)
			if got := resp.Unattached[0].Parent; got != tt.want {
				t.Errorf("parent = %q, want %q", got, tt.want)
			}
			if resp.Rows[0].Parent != "" {
				t.Errorf("the parent has a parent: %q", resp.Rows[0].Parent)
			}
		})
	}
}

func TestLineageFollowsEarlierIDs(t *testing.T) {
	dirs := linDirs(t)
	linRecord(t, dirs, linHostPar, `{"cliSessionId":"`+linParent+`","priorCliSessionIds":["`+linOld+`","../bad"]}`)
	linMeta(t, dirs, linOld)
	resp := ListResponse{Rows: []Familiar{linSessionRow(linParent, ""), linTreeRow(linTree)}}
	ReadLineage(dirs).Annotate(&resp, nil)
	if got := resp.Rows[1].Parent; got != linParent {
		t.Errorf("parent = %q, want the present id", got)
	}
}

func TestLineageSubagentWorktree(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(t *testing.T, dirs LineageDirs)
		row     Familiar
		want    string
	}{
		{"recorded", func(t *testing.T, d LineageDirs) { linMeta(t, d, linParent) }, linTreeRow(linTree), linParent},
		{"session in it", func(t *testing.T, d LineageDirs) { linMeta(t, d, linParent) }, linSessionRow(linChild, linTree), linParent},
		{"parent is the session in it", func(t *testing.T, d LineageDirs) { linMeta(t, d, linChild) }, linSessionRow(linChild, linTree), ""},
		{"no record", func(*testing.T, LineageDirs) {}, linTreeRow(linTree), ""},
		{"not under .claude/worktrees", func(t *testing.T, d LineageDirs) { linMeta(t, d, linParent) }, linTreeRow("/srv/demo/" + linAgent), ""},
		{"not an agent worktree", func(t *testing.T, d LineageDirs) { linMeta(t, d, linParent) }, linTreeRow("/srv/demo/app/.claude/worktrees/feature"), ""},
		{"no worktree", func(t *testing.T, d LineageDirs) { linMeta(t, d, linParent) }, linSessionRow(linChild, ""), ""},
		{"two sessions claim it", func(t *testing.T, d LineageDirs) {
			linMeta(t, d, linParent)
			linMeta(t, d, linOld)
		}, linTreeRow(linTree), ""},
		{"record is a directory", func(t *testing.T, d LineageDirs) {
			linWrite(t, d.Projects, filepath.Join("p", linParent, "subagents", linAgent+".meta.json", "x"), "")
		}, linTreeRow(linTree), ""},
		{"session directory is not an id", func(t *testing.T, d LineageDirs) { linMeta(t, d, ".hidden") }, linTreeRow(linTree), ""},
		{"subagents links outside", func(t *testing.T, d LineageDirs) {
			outside := t.TempDir()
			linWrite(t, outside, linAgent+".meta.json", "")
			linWrite(t, d.Projects, filepath.Join("p", linParent, "other"), "")
			if err := os.Symlink(outside, filepath.Join(d.Projects, "p", linParent, "subagents")); err != nil {
				t.Skip(err)
			}
		}, linTreeRow(linTree), ""},
		{"record layout changed", func(t *testing.T, d LineageDirs) {
			linWrite(t, d.Projects, filepath.Join("p", linParent, "agents", linAgent+".json"), "")
		}, linTreeRow(linTree), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dirs := linDirs(t)
			tt.prepare(t, dirs)
			resp := ListResponse{Rows: []Familiar{linSessionRow(linParent, ""), tt.row}}
			ReadLineage(dirs).Annotate(&resp, nil)
			if got := resp.Rows[1].Parent; got != tt.want {
				t.Errorf("parent = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLineageUnlistedParent(t *testing.T) {
	tests := []struct {
		name  string
		names func(string) string
		want  string
	}{
		{"known name", func(string) string { return linName }, linName},
		{"unknown name", func(string) string { return "" }, ""},
		{"no names", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dirs := linDirs(t)
			linMeta(t, dirs, linParent)
			resp := ListResponse{Rows: []Familiar{linTreeRow(linTree)}}
			ReadLineage(dirs).Annotate(&resp, tt.names)
			if row := resp.Rows[0]; row.Parent != "" || row.ParentName != tt.want {
				t.Errorf("parent = %q, name = %q, want name %q", row.Parent, row.ParentName, tt.want)
			}
		})
	}
}

func TestLineageParentTitle(t *testing.T) {
	const title, remembered = "demo title", "remembered name"
	record := func(title string) string {
		return `{"cliSessionId":"` + linParent + `","title":` + title + `}`
	}
	tests := []struct {
		name       string
		parent     string
		listed     bool
		names      func(string) string
		wantName   string
		wantParent string
	}{
		{"ended parent named", record(`"` + title + `"`), false, nil, title, ""},
		{"title over a remembered name", record(`"` + title + `"`), false, func(string) string { return remembered }, title, ""},
		{"no title", `{"cliSessionId":"` + linParent + `"}`, false, nil, "", ""},
		{"empty title", record(`""`), false, func(string) string { return remembered }, remembered, ""},
		{"blank title", record(`"  "`), false, nil, "", ""},
		{"reshaped title", record(`{"text":"x"}`), false, nil, "", ""},
		{"live name wins", record(`"` + title + `"`), true, func(string) string { return remembered }, "", linParent},
	}
	for _, tt := range tests {
		for _, via := range []string{"spawned", "subagent"} {
			t.Run(tt.name+"/"+via, func(t *testing.T) {
				dirs := linDirs(t)
				linRecord(t, dirs, linHostPar, tt.parent)
				child := linTreeRow(linTree)
				if via == "spawned" {
					linRecord(t, dirs, linHostChild, linChildRecord)
					child = linSessionRow(linChild, "")
				} else {
					linMeta(t, dirs, linParent)
				}
				resp := ListResponse{Rows: []Familiar{child}}
				if tt.listed {
					resp.Unattached = []Familiar{linSessionRow(linParent, "")}
				}
				ReadLineage(dirs).Annotate(&resp, tt.names)
				if row := resp.Rows[0]; row.Parent != tt.wantParent || row.ParentName != tt.wantName {
					t.Errorf("parent = %q, name = %q, want %q and %q", row.Parent, row.ParentName, tt.wantParent, tt.wantName)
				}
			})
		}
	}
}

func TestLineageKeepsTitlesOfParentsOnly(t *testing.T) {
	dirs := linDirs(t)
	linRecord(t, dirs, linHostPar, linParentRecord)
	before := ReadLineage(dirs)
	linRecord(t, dirs, linHostChild, linChildRecord)
	got := ReadLineage(dirs)
	if len(before.titles) != 0 || len(got.titles) != 1 || got.titles[linParent] == "" {
		t.Errorf("titles = %v then %v", before.titles, got.titles)
	}
	linRecord(t, dirs, linHostPar, strings.Replace(linParentRecord, "secret title", "renamed", 1))
	if got.Equal(ReadLineage(dirs)) {
		t.Error("a new title of a parent went unnoticed")
	}
	if held := fmt.Sprintf("%+v", got); strings.Contains(held, "prompt") {
		t.Errorf("another field was kept: %s", held)
	}
}

func TestDesktopRecordDecodesOnlyIDsAndTitle(t *testing.T) {
	var names func(reflect.Type) []string
	names = func(typ reflect.Type) (out []string) {
		for i := range typ.NumField() {
			field := typ.Field(i)
			out = append(out, field.Tag.Get("json"))
			if field.Type.Kind() == reflect.Struct {
				out = append(out, names(field.Type)...)
			}
		}
		return out
	}
	want := []string{"cliSessionId", "title", "priorCliSessionIds", "spawnedFrom", "sessionId"}
	if got := names(reflect.TypeFor[desktopRecord]()); !slices.Equal(got, want) {
		t.Errorf("decoded fields = %v, want %v", got, want)
	}
}

func TestLineageUnreadable(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent")
	dirs := linDirs(t)
	linRecord(t, dirs, "not-a-record", linParentRecord)
	linWrite(t, dirs.DesktopSessions, filepath.Join("account", "org", "local_dir.json", "x"), "")
	for _, d := range []LineageDirs{{}, {missing, missing}, dirs} {
		if got := ReadLineage(d); !got.Equal(Lineage{}) {
			t.Errorf("ReadLineage(%+v) = %+v, want nothing", d, got)
		}
	}
	if _, ok := readRecord(missing); ok {
		t.Error("read a missing record")
	}
	if _, ok := readRecord(t.TempDir()); ok {
		t.Error("read a directory")
	}
}

func TestLineageEqual(t *testing.T) {
	dirs := linDirs(t)
	before := ReadLineage(dirs)
	linMeta(t, dirs, linParent)
	after := ReadLineage(dirs)
	if before.Equal(after) || !after.Equal(ReadLineage(dirs)) {
		t.Errorf("before = %+v, after = %+v", before, after)
	}
}

func TestDefaultLineageDirs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	got := DefaultLineageDirs()
	want := filepath.Join(home, ".claude", "projects")
	if got.Projects != want || !strings.HasSuffix(got.DesktopSessions, filepath.Join("Claude", "claude-code-sessions")) {
		t.Errorf("dirs = %+v", got)
	}
}

func TestWatcherNameOf(t *testing.T) {
	w := NewWatcher(nil, WatcherOptions{})
	w.held = []Session{{ID: "live", Name: "one"}, {ID: "unnamed"}}
	w.ended = []endedSession{{Session: Session{ID: "gone", Name: "two"}}}
	for id, want := range map[string]string{"live": "one", "gone": "two", "unnamed": "", "never": ""} {
		if got := w.NameOf(id); got != want {
			t.Errorf("NameOf(%q) = %q, want %q", id, got, want)
		}
	}
}
