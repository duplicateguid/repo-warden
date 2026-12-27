package golemstats

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	samplePath = "testdata/stats-v1.json"
	// minimalDocument has every section and nothing in them.
	minimalDocument = `{"schema":1,"runs":{},"reliability":{},"timing":{},"security":{},"achievements":[]}`
)

func sample(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(samplePath)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// fakeGol writes a shell script that stands in for gol.
func fakeGol(t *testing.T, script string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script")
	}
	path := filepath.Join(t.TempDir(), "gol")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestParseReport_Sample(t *testing.T) {
	report, err := parseReport(sample(t), 30)
	if err != nil {
		t.Fatal(err)
	}
	s := report.Summary
	if s.Days != 30 || s.Runs != 12 || s.PassRate != 91 || s.TotalSeconds != 415 || s.TypicalCommand != "build" || s.TypicalSeconds != 88 {
		t.Errorf("totals = %+v", s)
	}
	if len(s.Latest) != 4 || s.LatestFailed != 1 || s.LongestSeconds != 98 || s.Latest[0].Passed || !s.Latest[1].Passed {
		t.Errorf("latest = %+v, failed %d, longest %v", s.Latest, s.LatestFailed, s.LongestSeconds)
	}
	if len(s.Slowest) != 3 || s.Slowest[0] != (StepTime{Name: "web", Seconds: 44}) {
		t.Errorf("slowest = %+v", s.Slowest)
	}
	if len(s.FailsMost) != 1 || s.FailsMost[0] != (StepFailures{Name: "web", Count: 1}) {
		t.Errorf("failsMost = %+v", s.FailsMost)
	}
	first := s.Achievements[0]
	if first.ID != "ten-in-a-row" || first.Title != "Ten in a row" || first.Group != "runs" || first.Tier != "bronze" ||
		len(first.Tiers) != 3 || first.Detail != "best 10" || !first.Earned || !strings.HasPrefix(first.Icon, "<svg") {
		t.Errorf("first achievement = %+v", first)
	}
	if !slices.ContainsFunc(s.Achievements, func(a Achievement) bool { return a.Group == "security" }) {
		t.Error("no security achievement")
	}
	for name, section := range map[string][]byte{
		"flaky": report.Golem.Reliability, "stepShare": report.Golem.Timing,
		"timeToFix": report.Golem.Security, "latest": report.Golem.Runs,
	} {
		if !strings.Contains(string(section), name) {
			t.Errorf("section is missing %q", name)
		}
	}
	if !report.HasData() {
		t.Error("HasData = false")
	}
}

func TestParseReport_EarnedAt(t *testing.T) {
	const at = "2026-12-20T10:30:00Z"
	const other = "2026-12-21T10:30:00Z"
	current, next := `"earned_at":`+strconv.Quote(at), `"earnedAt":`+strconv.Quote(other)
	for name, c := range map[string]struct{ fields, want string }{
		"absent":         {fields: `"earned":true`},
		"the key":        {fields: current, want: at},
		"the next key":   {fields: next, want: other},
		"both":           {fields: current + "," + next, want: at},
		"null":           {fields: `"earned_at":null`},
		"not a time":     {fields: `"earned_at":"soon"`},
		"an empty value": {fields: `"earned_at":""`},
	} {
		t.Run(name, func(t *testing.T) {
			document := strings.Replace(minimalDocument, `"achievements":[]`, `"achievements":[{`+c.fields+`}]`, 1)
			report, err := parseReport([]byte(document), 30)
			if err != nil {
				t.Fatal(err)
			}
			out, err := json.Marshal(report.Summary.Achievements[0])
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := json.Unmarshal(out, &got); err != nil {
				t.Fatal(err)
			}
			value, present := got["earnedAt"]
			if present != (c.want != "") || (present && value != c.want) {
				t.Errorf("earnedAt = %v (present %v), want %q", value, present, c.want)
			}
		})
	}
}

func TestParseReport_Rejects(t *testing.T) {
	tests := map[string]string{
		"not JSON":        "No runs saved yet.",
		"another schema":  strings.Replace(minimalDocument, `"schema":1`, `"schema":2`, 1),
		"no achievements": strings.Replace(minimalDocument, `,"achievements":[]`, "", 1),
		"no security":     strings.Replace(minimalDocument, `"security":{},`, "", 1),
		"null timing":     strings.Replace(minimalDocument, `"timing":{}`, `"timing":null`, 1),
		"wrong run types": strings.Replace(minimalDocument, `"runs":{}`, `"runs":{"runs":"many"}`, 1),
	}
	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := parseReport([]byte(raw), 30); !errors.Is(err, errGolFormat) {
				t.Errorf("err = %v, want errGolFormat", err)
			}
		})
	}
}

func TestParseReport_Empty(t *testing.T) {
	report, err := parseReport([]byte(minimalDocument), 0)
	if err != nil {
		t.Fatal(err)
	}
	s := report.Summary
	if s.PassRate != 0 || s.Latest == nil || s.Slowest == nil || s.FailsMost == nil || s.Achievements == nil || report.HasData() {
		t.Errorf("summary = %+v, hasData = %v", s, report.HasData())
	}
}

func TestSummary_LimitsAndSharedNames(t *testing.T) {
	latest := make([]string, latestBars+2)
	for i := range latest {
		latest[i] = `{"seconds":` + strconv.Itoa(i) + `,"result":"passed"}`
	}
	work := `[{"kind":"image","name":"web"},{"kind":"chart","name":"web"},{"kind":"","name":"a"},{"kind":"","name":"b"}]`
	raw := strings.Replace(minimalDocument, `"runs":{}`,
		`"runs":{"latest":[`+strings.Join(latest, ",")+`],"slowest":`+work+`,"failsMost":`+work+`}`, 1)
	report, err := parseReport([]byte(raw), 7)
	if err != nil {
		t.Fatal(err)
	}
	s := report.Summary
	if len(s.Latest) != latestBars || s.Latest[0].Seconds != 2 {
		t.Errorf("latest = %+v", s.Latest)
	}
	if len(s.Slowest) != topSteps || s.Slowest[0].Name != "web" || s.Slowest[1].Name != "web (chart)" {
		t.Errorf("slowest = %+v", s.Slowest)
	}
	if len(s.FailsMost) != topSteps || s.FailsMost[1].Name != "web (chart)" {
		t.Errorf("failsMost = %+v", s.FailsMost)
	}
}

func TestGolStats(t *testing.T) {
	document, err := filepath.Abs(samplePath)
	if err != nil {
		t.Fatal(err)
	}
	// The script answers only the expected arguments, in the repository.
	gol := Gol{
		Path: fakeGol(t, `[ "$*" = "stats --json --days 7" ] && [ -f marker ] && cat "$SAMPLE"`),
		Env:  []string{"SAMPLE=" + document, "PATH=/usr/bin:/bin"},
	}
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "marker"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := gol.Stats(context.Background(), repo, 7)
	if err != nil {
		t.Fatal(err)
	}
	if report.Summary.Runs != 12 || report.Summary.Days != 7 {
		t.Errorf("summary = %+v", report.Summary)
	}
}

func TestGolStats_Failures(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name   string
		script string
		ctx    context.Context
		want   error
	}{
		{name: "unknown flag", script: "echo unknown flag >&2; exit 2", ctx: context.Background()},
		{name: "not the format", script: "echo hello", ctx: context.Background(), want: errGolFormat},
		{name: "too much output", script: "head -c 9000000 /dev/zero", ctx: context.Background()},
		{name: "cancelled", script: "exit 0", ctx: cancelled, want: context.Canceled},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Gol{Path: fakeGol(t, tc.script)}.Stats(tc.ctx, t.TempDir(), 30)
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

// A gol that never answers is given up on when the time is over, and so is
// what it started, which still holds its output open.
func TestGolStats_GivesUpOnAStalledGol(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	gol := Gol{Path: fakeGol(t, "sleep 60 &\nsleep 60"), Env: []string{"PATH=/usr/bin:/bin"}}

	began := time.Now()
	_, err := gol.Stats(ctx, t.TempDir(), 30)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want context.DeadlineExceeded", err)
	}
	if took := time.Since(began); took > golTimeout/2 {
		t.Errorf("gave up after %v", took)
	}
}

func TestGolStats_RelativePaths(t *testing.T) {
	tests := map[string]struct{ gol, repo string }{
		"relative gol":  {gol: "bin/gol", repo: t.TempDir()},
		"relative repo": {gol: filepath.Join(t.TempDir(), "gol"), repo: "repo"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := (Gol{Path: tc.gol}).Stats(context.Background(), tc.repo, 30); !errors.Is(err, errGolPath) {
				t.Errorf("err = %v, want errGolPath", err)
			}
		})
	}
}

func TestLimitedBuffer(t *testing.T) {
	b := &limitedBuffer{limit: 4}
	if n, err := b.Write([]byte("abcd")); n != 4 || err != nil {
		t.Errorf("write within the limit = %d, %v", n, err)
	}
	if _, err := b.Write([]byte("e")); !errors.Is(err, errGolOutput) {
		t.Errorf("write past the limit = %v", err)
	}
	if b.buf.String() != "abcd" {
		t.Errorf("kept %q", b.buf.String())
	}
}
