package jobs

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

const cantripName = "greet"

// cantripsOf finds c under cantripName, and nothing else.
func cantripsOf(c config.Cantrip) FindCantrip {
	return func(name string) (config.Cantrip, bool) { return c, name == cantripName }
}

func cantripRecord(t *testing.T, store *Store, repo, name string) string {
	t.Helper()
	input, err := json.Marshal(CantripInput{Name: name})
	if err != nil {
		t.Fatal(err)
	}
	rec := Record{Job: Job{Kind: KindCantrip, Label: name}, RepoPath: repo, Input: input}
	if repo != "" {
		rec.RepoID = git.PathToID(repo)
	}
	return mustCreate(t, store, rec).ID
}

func TestRunCantrip(t *testing.T) {
	tests := map[string]struct {
		cantrip config.Cantrip
		name    string
		noRepo  bool
		noFind  bool
		want    State
		output  string
		err     error
	}{
		"succeeds": {cantrip: config.Cantrip{Run: "echo hello {repo.name}"}, want: StateDone, output: "hello "},
		"keeps what goes to standard error": {
			cantrip: config.Cantrip{Run: "echo oops >&2; exit 3"}, want: StateFailed, output: "oops",
		},
		"condition holds":    {cantrip: config.Cantrip{Run: "echo ran", Condition: "true"}, want: StateDone, output: "ran"},
		"condition does not": {cantrip: config.Cantrip{Run: "echo ran", Condition: "false"}, want: StateFailed, err: ErrNotAllowed},
		"other repository":   {cantrip: config.Cantrip{Run: "echo ran", Repos: "no-such-*"}, want: StateFailed, err: ErrNotAllowed},
		"detached":           {cantrip: config.Cantrip{Run: "echo ran", Detach: true}, want: StateFailed, err: ErrNotAllowed},
		"unsafe placeholder": {cantrip: config.Cantrip{Run: `echo "{repo}"`}, want: StateFailed, err: ErrNotAllowed},
		"no such cantrip":    {name: "gone", want: StateFailed, err: ErrNotAllowed},
		"nothing to find in": {noFind: true, want: StateFailed, err: ErrNotAllowed},
		"no repository":      {cantrip: config.Cantrip{Run: "echo ran"}, noRepo: true, want: StateFailed, err: ErrNotAllowed},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			repo := t.TempDir()
			if tt.noRepo {
				repo = ""
			}
			r := newRunner(t, repo)
			if !tt.noFind {
				r.UseCantrips(cantripsOf(tt.cantrip))
			}
			named := cantripName
			if tt.name != "" {
				named = tt.name
			}
			id := cantripRecord(t, r.store, repo, named)

			err := r.Run(t.Context(), id)

			if tt.err != nil && !errors.Is(err, tt.err) {
				t.Errorf("Run() = %v, want %v", err, tt.err)
			}
			rec := wantState(t, r.store, id, tt.want)
			if !strings.Contains(r.out.String(), tt.output) {
				t.Errorf("output = %q, want %q in it", r.out, tt.output)
			}
			if tt.want == StateDone && (rec.ExitCode == nil || *rec.ExitCode != 0) {
				t.Errorf("exit code = %v, want 0", rec.ExitCode)
			}
		})
	}
}

func TestRunCantripWithUnreadableInput(t *testing.T) {
	repo := t.TempDir()
	r := newRunner(t, repo)
	id := mustCreate(t, r.store, Record{
		Job: Job{Kind: KindCantrip, RepoID: git.PathToID(repo)}, RepoPath: repo, Input: json.RawMessage(`3`),
	}).ID

	if err := r.Run(t.Context(), id); err == nil {
		t.Error("Run() succeeded")
	}
	wantState(t, r.store, id, StateFailed)
}

func TestStartCantrip(t *testing.T) {
	repo := t.TempDir()
	spec := Spec{Kind: KindCantrip, RepoPath: repo, Label: cantripName, Input: CantripInput{Name: cantripName}}

	m, _ := newManager(t, repo)
	if _, err := m.Start(t.Context(), spec); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("Start() without cantrips = %v", err)
	}

	m.UseCantrips(cantripsOf(config.Cantrip{Run: "echo"}))
	for range MaxCommandsPerRepo {
		if _, err := m.Start(t.Context(), spec); err != nil {
			t.Fatalf("Start() = %v", err)
		}
	}
	if _, err := m.Start(t.Context(), spec); !errors.Is(err, ErrTooMany) {
		t.Errorf("Start() over the limit = %v", err)
	}
}

func TestReady(t *testing.T) {
	m, queue := newManager(t)
	if err := m.Ready(t.Context(), KindCantrip); err != nil {
		t.Errorf("Ready() = %v", err)
	}
	if err := m.Ready(t.Context(), Kind("nothing")); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("Ready() of no kind = %v", err)
	}
	queue.broken = true
	if err := m.Ready(t.Context(), KindCantrip); !errors.Is(err, errQueue) {
		t.Errorf("Ready() without pueue = %v", err)
	}
}
