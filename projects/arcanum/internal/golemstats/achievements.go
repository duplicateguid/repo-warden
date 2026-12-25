package golemstats

import "strconv"

const bestPrefix = "best "

// achievements works out the milestones from every saved run of a repository.
func achievements(runs []Run) []Achievement {
	streak := bestPassingStreak(runs)
	return []Achievement{
		{
			ID:          "ten-in-a-row",
			Title:       "Ten in a row",
			Description: "ten passing runs without a failure",
			Earned:      streak >= streakTarget,
			Progress:    fraction(streak, streakTarget),
			Detail:      bestPrefix + strconv.Itoa(streak),
		},
		{
			ID:          "quick-fix",
			Title:       "Quick fix",
			Description: "back to passing within 2 minutes",
			Earned:      hasQuickFix(runs),
			Progress:    boolFraction(hasQuickFix(runs)),
		},
		{
			ID:          "golem-keeper",
			Title:       "Golem keeper",
			Description: "500 runs in one repository",
			Earned:      len(runs) >= keeperTarget,
			Progress:    fraction(len(runs), keeperTarget),
			Detail:      strconv.Itoa(len(runs)),
		},
	}
}

func fraction(value, target int) float64 {
	return min(1, float64(value)/float64(target))
}

func boolFraction(earned bool) float64 {
	if earned {
		return 1
	}
	return 0
}

// bestPassingStreak is the longest run of consecutive passes.
func bestPassingStreak(runs []Run) int {
	best, current := 0, 0
	for _, run := range runs {
		if run.Result != resultPassed {
			current = 0
			continue
		}
		current++
		best = max(best, current)
	}
	return best
}

// hasQuickFix reports whether a command that failed passed again within two
// minutes.
func hasQuickFix(runs []Run) bool {
	lastFailure := map[string]Run{}
	for _, run := range runs {
		if run.Result != resultPassed {
			lastFailure[run.Command] = run
			continue
		}
		failed, ok := lastFailure[run.Command]
		if ok && run.At.Sub(failed.At) <= quickFixLimit {
			return true
		}
		delete(lastFailure, run.Command)
	}
	return false
}
