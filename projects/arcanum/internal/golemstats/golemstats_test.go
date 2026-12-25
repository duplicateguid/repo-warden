package golemstats

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

const (
	repoKey    = "github.com/acme/widget"
	cmdBuild   = "build pnpm"
	cmdGo      = "build go"
	stepBuild  = "Build widget"
	stepSBOM   = "Generate SBOM"
	resultFail = "failed"
)

var now = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func run(command, result string, ago time.Duration, seconds float64, steps ...Step) Run {
	return Run{Schema: schemaVersion, Repo: repoKey, At: now.Add(-ago), Command: command, Result: result, Seconds: seconds, Steps: steps}
}

func TestRepoKey(t *testing.T) {
	tests := []struct{ in, want string }{
		{in: "git@github.com:acme/widget.git", want: repoKey},
		{in: "https://github.com/acme/widget.git", want: repoKey},
		{in: "https://github.com/acme/widget/", want: repoKey},
		{in: "ssh://git@github.com/acme/widget", want: repoKey},
		{in: "", want: ""},
	}
	for _, tc := range tests {
		if got := RepoKey(tc.in); got != tc.want {
			t.Errorf("RepoKey(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestDir(t *testing.T) {
	t.Setenv(configDirEnv, "/custom")
	if got, want := Dir(), filepath.Join("/custom", statsDirName); got != want {
		t.Errorf("Dir = %q, want %q", got, want)
	}
	t.Setenv(configDirEnv, "")
	t.Setenv("XDG_CONFIG_HOME", "/xdg")
	if got, want := Dir(), filepath.Join("/xdg", golemDirName, statsDirName); got != want {
		t.Errorf("Dir = %q, want %q", got, want)
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	lines := `{"schema":1,"repo":"github.com/acme/widget","at":"2026-12-24T10:00:00Z","command":"build go","result":"passed","seconds":2}
not json
{"schema":2,"repo":"github.com/acme/widget","at":"2026-12-24T11:00:00Z","command":"future","result":"passed","seconds":1}
{"schema":1,"repo":"github.com/acme/widget","at":"2026-12-24T09:00:00Z","command":"build pnpm","result":"failed","seconds":3,"steps":[{"name":"Build widget","seconds":3,"result":"failed"}]}
`
	if err := os.WriteFile(filepath.Join(dir, "github.com_acme_widget.jsonl"), []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}

	runs, err := Load(dir, repoKey)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(runs) != 2 || runs[0].Command != cmdBuild || runs[1].Command != cmdGo {
		t.Fatalf("runs = %+v, want the two readable runs, oldest first", runs)
	}
	if len(runs[0].Steps) != 1 || runs[0].Steps[0].Name != stepBuild {
		t.Errorf("steps = %+v, want one %q step", runs[0].Steps, stepBuild)
	}

	for _, tc := range []struct{ name, dir, key string }{
		{name: "no saved runs", dir: dir, key: "github.com/acme/other"},
		{name: "no stats directory", dir: "", key: repoKey},
		{name: "no remote", dir: dir, key: ""},
	} {
		if got, err := Load(tc.dir, tc.key); err != nil || got != nil {
			t.Errorf("%s: Load = %v, %v, want nothing", tc.name, got, err)
		}
	}

	if err := os.Mkdir(filepath.Join(dir, "github.com_acme_dir.jsonl"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir, "github.com/acme/dir"); err == nil {
		t.Error("expected an error for an unreadable stats file")
	}
}

func TestSummarise(t *testing.T) {
	runs := []Run{
		run(cmdBuild, resultPassed, 40*24*time.Hour, 100, Step{Name: stepBuild, Seconds: 100, Result: resultPassed}),
		run(cmdBuild, resultPassed, 3*time.Hour, 10, Step{Name: stepBuild, Seconds: 10, Result: resultPassed}),
		run(cmdGo, resultPassed, 2*time.Hour, 4, Step{Name: stepBuild, Seconds: 1, Result: resultPassed}, Step{Name: stepSBOM, Seconds: 3, Result: resultPassed}),
		run(cmdBuild, resultFail, time.Hour, 30, Step{Name: stepBuild, Seconds: 30, Result: resultFail}),
		run(cmdBuild, resultPassed, 59*time.Minute, 20, Step{Name: stepBuild, Seconds: 20, Result: resultPassed}),
	}

	got := Summarise(runs, 30, now)
	if got.Runs != 4 || got.PassRate != 75 || got.TotalSeconds != 64 {
		t.Errorf("runs/pass/total = %d/%d/%v, want 4/75/64", got.Runs, got.PassRate, got.TotalSeconds)
	}
	if got.TypicalCommand != cmdBuild || got.TypicalSeconds != 20 {
		t.Errorf("typical = %q %v, want %q 20", got.TypicalCommand, got.TypicalSeconds, cmdBuild)
	}
	if len(got.Latest) != 3 || got.LongestSeconds != 30 || got.LatestFailed != 1 {
		t.Errorf("latest = %d bars, longest %v, failed %d; want 3, 30, 1", len(got.Latest), got.LongestSeconds, got.LatestFailed)
	}
	wantSlowest := []StepTime{{Name: stepBuild, Seconds: 15}, {Name: stepSBOM, Seconds: 3}}
	if !reflect.DeepEqual(got.Slowest, wantSlowest) {
		t.Errorf("slowest = %+v, want %+v", got.Slowest, wantSlowest)
	}
	wantFails := []StepFailures{{Name: stepBuild, Count: 1}}
	if !reflect.DeepEqual(got.FailsMost, wantFails) {
		t.Errorf("failsMost = %+v, want %+v", got.FailsMost, wantFails)
	}

	if all := Summarise(runs, 0, now); all.Runs != 5 {
		t.Errorf("all-time runs = %d, want 5", all.Runs)
	}

	empty := Summarise(nil, 30, now)
	if empty.Runs != 0 || empty.Latest == nil || empty.Slowest == nil || empty.FailsMost == nil || len(empty.Achievements) != 3 {
		t.Errorf("empty summary = %+v, want zero runs with empty lists and three achievements", empty)
	}
}

func TestSummariseKeepsOnlyTheLatestBars(t *testing.T) {
	var runs []Run
	for i := range latestBars + 5 {
		runs = append(runs, run(cmdBuild, resultPassed, time.Duration(latestBars+5-i)*time.Minute, float64(i)))
	}
	got := Summarise(runs, 0, now)
	if len(got.Latest) != latestBars || got.Latest[0].Seconds != 5 {
		t.Errorf("latest = %d bars starting at %v, want %d starting at 5", len(got.Latest), got.Latest[0].Seconds, latestBars)
	}
}

func TestMostUsedCommandBreaksTiesByName(t *testing.T) {
	runs := []Run{run("b", resultPassed, 0, 1), run("a", resultPassed, 0, 1)}
	if got := mostUsedCommand(runs); got != "a" {
		t.Errorf("mostUsedCommand = %q, want a", got)
	}
}

func TestMedian(t *testing.T) {
	tests := []struct {
		in   []float64
		want float64
	}{
		{in: nil, want: 0},
		{in: []float64{3, 1, 2}, want: 2},
		{in: []float64{4, 1, 3, 2}, want: 2.5},
	}
	for _, tc := range tests {
		if got := median(tc.in); got != tc.want {
			t.Errorf("median(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestAchievements(t *testing.T) {
	passes := func(n int) []Run {
		runs := make([]Run, n)
		for i := range runs {
			runs[i] = run(cmdBuild, resultPassed, time.Duration(n-i)*time.Hour, 1)
		}
		return runs
	}
	quick := []Run{run(cmdBuild, resultFail, 10*time.Minute, 1), run(cmdBuild, resultPassed, 9*time.Minute, 1)}
	slow := []Run{run(cmdBuild, resultFail, 10*time.Minute, 1), run(cmdBuild, resultPassed, 5*time.Minute, 1)}
	otherCommand := []Run{run(cmdBuild, resultFail, 10*time.Minute, 1), run(cmdGo, resultPassed, 9*time.Minute, 1)}

	tests := []struct {
		name   string
		runs   []Run
		earned map[string]bool
	}{
		{name: "nothing yet", runs: nil, earned: map[string]bool{}},
		{name: "ten passes in a row", runs: passes(10), earned: map[string]bool{"ten-in-a-row": true}},
		{name: "nine passes", runs: passes(9), earned: map[string]bool{}},
		{name: "fixed within two minutes", runs: quick, earned: map[string]bool{"quick-fix": true}},
		{name: "fixed too slowly", runs: slow, earned: map[string]bool{}},
		{name: "a different command passing is not a fix", runs: otherCommand, earned: map[string]bool{}},
		{name: "five hundred runs", runs: passes(keeperTarget), earned: map[string]bool{"ten-in-a-row": true, "golem-keeper": true}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for _, a := range achievements(tc.runs) {
				if a.Earned != tc.earned[a.ID] {
					t.Errorf("%s earned = %v, want %v", a.ID, a.Earned, tc.earned[a.ID])
				}
				if a.Progress < 0 || a.Progress > 1 {
					t.Errorf("%s progress = %v, want 0 to 1", a.ID, a.Progress)
				}
			}
		})
	}
}
