// Package golemstats gives the stats golem saves on this machine for one
// repository: from `gol stats --json`, or else by summarising the saved runs
// itself, the way `gol stats` does.
//
// It only reads those runs. Entry points: Gol.Stats, Load and Summarise.
package golemstats

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// schemaVersion is the run record layout this package understands.
	schemaVersion = 1

	configDirEnv  = "GOLEM_CONFIG_DIR"
	golemDirName  = "golem"
	statsDirName  = "stats"
	statsFileExt  = ".jsonl"
	resultPassed  = "passed"
	gitSuffix     = ".git"
	latestBars    = 12
	topSteps      = 3
	hoursPerDay   = 24
	percent       = 100
	streakTarget  = 10
	keeperTarget  = 500
	quickFixLimit = 2 * time.Minute
)

// Step is one named stage of a run.
type Step struct {
	Name    string  `json:"name"`
	Seconds float64 `json:"seconds"`
	Result  string  `json:"result"`
}

// Run is one saved golem run.
type Run struct {
	Schema  int       `json:"schema"`
	Repo    string    `json:"repo"`
	At      time.Time `json:"at"`
	Command string    `json:"command"`
	Result  string    `json:"result"`
	Seconds float64   `json:"seconds"`
	Steps   []Step    `json:"steps"`
}

// Bar is one run of the most-used command, for the recent-runs chart.
type Bar struct {
	At      time.Time `json:"at"`
	Seconds float64   `json:"seconds"`
	Passed  bool      `json:"passed"`
}

// StepTime is how long a step typically takes.
type StepTime struct {
	Name    string  `json:"name"`
	Seconds float64 `json:"seconds"`
}

// StepFailures is how often a step failed.
type StepFailures struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// AchievementGroup is the part of golem's stats an achievement belongs to.
type AchievementGroup string

const (
	GroupRuns     AchievementGroup = "runs"
	GroupSecurity AchievementGroup = "security"
)

// Tier is a level of an achievement, lowest first.
type Tier string

const (
	TierBronze Tier = "bronze"
	TierSilver Tier = "silver"
	TierGold   Tier = "gold"
)

// Achievement is a milestone worked out from the saved runs.
type Achievement struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Earned      bool   `json:"earned"`
	// Progress is from 0 to 1.
	Progress float64 `json:"progress"`
	Detail   string  `json:"detail,omitempty"`
	// Group and the fields below are set only when golem worked the achievement
	// out.
	Group AchievementGroup `json:"group,omitempty"`
	// Tier is the tier reached, absent before the first one.
	Tier Tier `json:"tier,omitempty"`
	// Tiers is absent for an achievement without tiers.
	Tiers []Tier `json:"tiers,omitempty"`
	// Icon is the badge as SVG. Show it as an image from a data URI, never as
	// markup.
	Icon string `json:"icon,omitempty"`
	// EarnedAt is when the tier it now has was earned. Only golem-stats 1.4.0 or
	// later says; it is absent when not earned or unknown, and never worked out
	// here.
	EarnedAt *time.Time `json:"earnedAt,omitempty"`
}

// Summary is what the repo detail pane shows of the golem runs saved on this
// machine for one repository.
type Summary struct {
	// Days is the window in days; 0 covers every saved run.
	Days int `json:"days"`
	Runs int `json:"runs"`
	// PassRate is the percentage of runs that passed.
	PassRate       int            `json:"passRate"`
	TotalSeconds   float64        `json:"totalSeconds"`
	TypicalCommand string         `json:"typicalCommand,omitempty"`
	TypicalSeconds float64        `json:"typicalSeconds"`
	Latest         []Bar          `json:"latest"`
	LongestSeconds float64        `json:"longestSeconds"`
	LatestFailed   int            `json:"latestFailed"`
	Slowest        []StepTime     `json:"slowest"`
	FailsMost      []StepFailures `json:"failsMost"`
	Achievements   []Achievement  `json:"achievements"`
}

// Dir returns the directory golem saves runs in.
func Dir() string {
	if dir := os.Getenv(configDirEnv); dir != "" {
		return filepath.Join(dir, statsDirName)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, golemDirName, statsDirName)
}

// RepoKey turns a git remote URL into the name golem files a repository
// under, such as github.com/owner/name. It returns "" for an empty URL.
func RepoKey(remoteURL string) string {
	key := strings.TrimSpace(remoteURL)
	if _, rest, found := strings.Cut(key, "://"); found {
		key = rest
	}
	if _, rest, found := strings.Cut(key, "@"); found {
		key = rest
	}
	key = strings.Replace(key, ":", "/", 1)
	return strings.TrimSuffix(strings.TrimSuffix(key, "/"), gitSuffix)
}

// Load reads every saved run of a repository, oldest first. A repository
// with no saved runs yields none, without an error.
func Load(dir, repoKey string) ([]Run, error) {
	if dir == "" || repoKey == "" {
		return nil, nil
	}
	name := strings.ReplaceAll(repoKey, "/", "_") + statsFileExt
	file, err := os.Open(filepath.Join(dir, name)) //nolint:gosec // path is built from golem's own directory
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	var runs []Run
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		var run Run
		// A line this package cannot read, or of a newer layout, is skipped
		// so one bad record does not hide the rest.
		if json.Unmarshal(scanner.Bytes(), &run) != nil || run.Schema != schemaVersion {
			continue
		}
		runs = append(runs, run)
	}
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].At.Before(runs[j].At) })
	return runs, scanner.Err()
}

// Summarise works out the summary of the runs from the last `days` days, or
// of all of them when days is 0. Achievements always consider every run.
func Summarise(all []Run, days int, now time.Time) Summary {
	runs := within(all, days, now)
	summary := Summary{
		Days:         days,
		Runs:         len(runs),
		Latest:       []Bar{},
		Slowest:      []StepTime{},
		FailsMost:    []StepFailures{},
		Achievements: achievements(all),
	}
	if len(runs) == 0 {
		return summary
	}

	passed := 0
	for _, run := range runs {
		summary.TotalSeconds += run.Seconds
		if run.Result == resultPassed {
			passed++
		}
	}
	summary.PassRate = (passed*percent + len(runs)/2) / len(runs)

	summary.TypicalCommand = mostUsedCommand(runs)
	summary.fillLatest(runs)
	summary.Slowest, summary.FailsMost = stepStats(runs)
	return summary
}

func within(runs []Run, days int, now time.Time) []Run {
	if days <= 0 {
		return runs
	}
	cutoff := now.Add(-time.Duration(days) * hoursPerDay * time.Hour)
	var kept []Run
	for _, run := range runs {
		if !run.At.Before(cutoff) {
			kept = append(kept, run)
		}
	}
	return kept
}

// mostUsedCommand returns the command with the most runs; ties go to the one
// that comes first alphabetically, so the answer does not change between calls.
func mostUsedCommand(runs []Run) string {
	counts := map[string]int{}
	for _, run := range runs {
		counts[run.Command]++
	}
	best := ""
	for command, count := range counts {
		if count > counts[best] || (count == counts[best] && command < best) {
			best = command
		}
	}
	return best
}

// fillLatest records the typical time and the most recent runs of the
// most-used command.
func (s *Summary) fillLatest(runs []Run) {
	var seconds []float64
	for _, run := range runs {
		if run.Command != s.TypicalCommand {
			continue
		}
		seconds = append(seconds, run.Seconds)
		s.Latest = append(s.Latest, Bar{At: run.At, Seconds: run.Seconds, Passed: run.Result == resultPassed})
	}
	s.TypicalSeconds = median(seconds)
	if len(s.Latest) > latestBars {
		s.Latest = s.Latest[len(s.Latest)-latestBars:]
	}
	for _, bar := range s.Latest {
		s.LongestSeconds = max(s.LongestSeconds, bar.Seconds)
		if !bar.Passed {
			s.LatestFailed++
		}
	}
}

// stepStats returns the slowest steps by typical time and the steps that
// failed most often.
func stepStats(runs []Run) ([]StepTime, []StepFailures) {
	seconds := map[string][]float64{}
	failures := map[string]int{}
	for _, run := range runs {
		for _, step := range run.Steps {
			seconds[step.Name] = append(seconds[step.Name], step.Seconds)
			if step.Result != resultPassed {
				failures[step.Name]++
			}
		}
	}

	slowest := make([]StepTime, 0, len(seconds))
	for name, values := range seconds {
		slowest = append(slowest, StepTime{Name: name, Seconds: median(values)})
	}
	sort.Slice(slowest, func(i, j int) bool {
		if slowest[i].Seconds != slowest[j].Seconds {
			return slowest[i].Seconds > slowest[j].Seconds
		}
		return slowest[i].Name < slowest[j].Name
	})

	failsMost := make([]StepFailures, 0, len(failures))
	for name, count := range failures {
		failsMost = append(failsMost, StepFailures{Name: name, Count: count})
	}
	sort.Slice(failsMost, func(i, j int) bool {
		if failsMost[i].Count != failsMost[j].Count {
			return failsMost[i].Count > failsMost[j].Count
		}
		return failsMost[i].Name < failsMost[j].Name
	})

	return slowest[:min(len(slowest), topSteps)], failsMost[:min(len(failsMost), topSteps)]
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}
