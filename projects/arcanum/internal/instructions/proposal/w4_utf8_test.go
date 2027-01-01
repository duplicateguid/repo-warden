package proposal

import (
	"os"
	"testing"
)

// badName has a byte that is not UTF-8, which a JSON record would replace.
const badName = "caf\xe9"

// badFile writes a file, or skips where the file system takes no such name.
func (f *fixture) badFile(rel string) {
	f.t.Helper()
	f.mkdir("code/app")
	if err := os.WriteFile(f.path("code/app/"+badName), nil, 0o600); err != nil {
		f.t.Skip("the file system takes no name that is not UTF-8")
	}
	f.remove("code/app/" + badName)
	f.write(rel, oldText)
}

func TestW4_NothingTheRecordWouldChangeIsProposed(t *testing.T) {
	const agents = "code/app/AGENTS.md"
	linked := func(f *fixture) {
		f.badFile("code/app/" + badName + ".md")
		f.link(badName+".md", agents)
	}
	tests := []struct {
		name  string
		setUp func(f *fixture) (repoID string, c Change)
	}{
		{"the real file", func(f *fixture) (string, Change) {
			linked(f)
			return appID, f.change(agents, newText)
		}},
		{"the path", func(f *fixture) (string, Change) {
			f.badFile(".claude/rules/" + badName + ".md")
			return "", f.change(".claude/rules/"+badName+".md", newText)
		}},
		{"the root of a new file", func(f *fixture) (string, Change) {
			f.badFile(badName + "/x")
			f.remove(".claude")
			f.link(badName, ".claude")
			return "", creation(PlaceClaudeRule, "x")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			repoID, c := tt.setUp(f)
			_, err := f.store.Create(draft(repoID, c), f.env())
			wantErr(t, err, ErrRefused)
		})
	}
}
