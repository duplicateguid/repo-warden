package golemstats

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

const (
	// golSchema is the version of `gol stats --json` this package understands.
	golSchema = 1

	// golTimeout bounds `gol stats --json`, so a stalled gol cannot hold the
	// request. golWaitDelay bounds the wait for its output to close after it
	// exits or is killed, since the plugin it started can keep the pipe open.
	golTimeout   = 10 * time.Second
	golWaitDelay = time.Second

	// golOutputLimit is the most that is read of what gol prints.
	golOutputLimit = 8 << 20
)

var (
	errGolPath   = errors.New("gol: the executable and repository paths must be absolute")
	errGolOutput = errors.New("gol: the output is too large")
	errGolFormat = errors.New("gol: the output is not stats this package understands")
)

// Golem is what only golem works out, passed on as `gol stats --json` printed
// it. The README of the stats plugin describes each section.
type Golem struct {
	Runs        json.RawMessage `json:"runs"`
	Reliability json.RawMessage `json:"reliability"`
	Timing      json.RawMessage `json:"timing"`
	Security    json.RawMessage `json:"security"`
}

// Report is the stats of one repository as golem worked them out.
type Report struct {
	Summary Summary
	Golem   Golem
}

// HasData reports whether golem saved any run or scan the report covers.
func (r Report) HasData() bool {
	var security struct {
		Available bool `json:"available"`
	}
	_ = json.Unmarshal(r.Golem.Security, &security)
	return r.Summary.Runs > 0 || security.Available
}

// golDocument is the object `gol stats --json` prints.
type golDocument struct {
	Schema int `json:"schema"`
	Golem
	Achievements []golAchievement `json:"achievements"`
}

type golRuns struct {
	Runs    int     `json:"runs"`
	Passed  int     `json:"passed"`
	Failed  int     `json:"failed"`
	Seconds float64 `json:"seconds"`
	Main    string  `json:"main"`
	Typical float64 `json:"typical"`
	Latest  []struct {
		At      time.Time `json:"at"`
		Seconds float64   `json:"seconds"`
		Result  string    `json:"result"`
	} `json:"latest"`
	Slowest []struct {
		golWork
		Typical float64 `json:"typical"`
	} `json:"slowest"`
	FailsMost []struct {
		golWork
		Failed int `json:"failed"`
	} `json:"failsMost"`
}

// golWork names a project, image, chart or step; kind is empty for a step.
type golWork struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type golAchievement struct {
	ID       string           `json:"id"`
	Name     string           `json:"name"`
	About    string           `json:"about"`
	Group    AchievementGroup `json:"group"`
	Earned   bool             `json:"earned"`
	Tier     Tier             `json:"tier"`
	Tiers    []Tier           `json:"tiers"`
	Progress float64          `json:"progress"`
	Now      string           `json:"now"`
	Icon     string           `json:"icon"`
	// Read as text, so that a time this cannot read costs only the date and
	// not the whole answer. A later plugin may rename the key to the second.
	EarnedAt     string `json:"earned_at"`
	EarnedAtNext string `json:"earnedAt"`
}

// limitedBuffer keeps what is written to it up to limit, then fails.
type limitedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > b.limit {
		return 0, errGolOutput
	}
	return b.buf.Write(p)
}

// Gol is the golem CLI to ask.
type Gol struct {
	Path string   // absolute path of the executable
	Env  []string // environment it runs in
}

// Stats runs `gol stats --json` in repoDir for the last `days` days, or for
// everything when days is 0. It fails when gol or its stats plugin cannot give
// the answer, so the caller can work out the stats itself.
func (g Gol) Stats(ctx context.Context, repoDir string, days int) (Report, error) {
	// A relative path would be looked up from repoDir, and so could run a
	// file that the repository holds.
	if !filepath.IsAbs(g.Path) || !filepath.IsAbs(repoDir) {
		return Report{}, errGolPath
	}
	ctx, cancel := context.WithTimeout(ctx, golTimeout)
	defer cancel()

	out := &limitedBuffer{limit: golOutputLimit}
	cmd := exec.CommandContext(ctx, g.Path, "stats", "--json", "--days", strconv.Itoa(days)) //nolint:gosec // golem's own CLI, by absolute path
	cmd.Dir = repoDir
	cmd.Env = g.Env
	cmd.Stdout = out
	cmd.WaitDelay = golWaitDelay
	if err := cmd.Run(); err != nil {
		return Report{}, fmt.Errorf("gol stats: %w", errors.Join(err, ctx.Err()))
	}
	return parseReport(out.buf.Bytes(), days)
}

// parseReport reads what `gol stats --json` printed.
func parseReport(raw []byte, days int) (Report, error) {
	var doc golDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return Report{}, errors.Join(errGolFormat, err)
	}
	if doc.Schema != golSchema || doc.Achievements == nil {
		return Report{}, errGolFormat
	}
	for _, section := range []json.RawMessage{doc.Runs, doc.Reliability, doc.Timing, doc.Security} {
		if !bytes.HasPrefix(section, []byte("{")) {
			return Report{}, errGolFormat
		}
	}
	var runs golRuns
	if err := json.Unmarshal(doc.Runs, &runs); err != nil {
		return Report{}, errors.Join(errGolFormat, err)
	}
	summary := runs.summary(days)
	for _, a := range doc.Achievements {
		summary.Achievements = append(summary.Achievements, a.achievement())
	}
	return Report{Summary: summary, Golem: doc.Golem}, nil
}

// summary puts golem's runs into the shape Summarise gives.
func (r golRuns) summary(days int) Summary {
	out := Summary{
		Days:           days,
		Runs:           r.Runs,
		TotalSeconds:   r.Seconds,
		TypicalCommand: r.Main,
		TypicalSeconds: r.Typical,
		Latest:         []Bar{},
		Slowest:        []StepTime{},
		FailsMost:      []StepFailures{},
		Achievements:   []Achievement{},
	}
	// As gol does, a stopped run counts neither as passed nor as failed.
	if ended := r.Passed + r.Failed; ended > 0 {
		out.PassRate = (r.Passed*percent + ended/2) / ended
	}
	for _, run := range r.Latest[max(0, len(r.Latest)-latestBars):] {
		bar := Bar{At: run.At, Seconds: run.Seconds, Passed: run.Result == resultPassed}
		out.Latest = append(out.Latest, bar)
		out.LongestSeconds = max(out.LongestSeconds, bar.Seconds)
		if !bar.Passed {
			out.LatestFailed++
		}
	}
	// The boards tell entries apart by name, and an image and a chart can
	// share one.
	seen := map[string]bool{}
	for _, work := range r.Slowest[:min(len(r.Slowest), topSteps)] {
		out.Slowest = append(out.Slowest, StepTime{Name: work.label(seen), Seconds: work.Typical})
	}
	seen = map[string]bool{}
	for _, work := range r.FailsMost[:min(len(r.FailsMost), topSteps)] {
		out.FailsMost = append(out.FailsMost, StepFailures{Name: work.label(seen), Count: work.Failed})
	}
	return out
}

// label is the name of the work, with its kind when the name is already taken.
func (w golWork) label(seen map[string]bool) string {
	name := w.Name
	if seen[name] {
		name += " (" + w.Kind + ")"
	}
	seen[name] = true
	return name
}

func (a golAchievement) achievement() Achievement {
	return Achievement{
		ID:          a.ID,
		Title:       a.Name,
		Description: a.About,
		Earned:      a.Earned,
		Progress:    a.Progress,
		Detail:      a.Now,
		Group:       a.Group,
		Tier:        a.Tier,
		Tiers:       a.Tiers,
		Icon:        a.Icon,
		EarnedAt:    timestamp(cmp.Or(a.EarnedAt, a.EarnedAtNext)),
	}
}

// timestamp is the RFC 3339 time in text, or nil when it holds none.
func timestamp(text string) *time.Time {
	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return nil
	}
	return &at
}
