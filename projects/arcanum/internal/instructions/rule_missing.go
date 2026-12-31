package instructions

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const (
	missingText       = "No instruction file for any tool, with %s in the last 30 days%s."
	automationClause  = " and a Taskfile, Makefile or CI workflow"
	claudeSessionNoun = "Claude session"
)

// missingRule reports each repository that has no instruction file of its own,
// the most used first, then those with automation. One that was not looked
// through in full is left out.
func missingRule(r Report) []Finding {
	var bare []Repo
	for _, repo := range r.Repos {
		if len(repo.FileIDs) == 0 && !repo.Partial {
			bare = append(bare, repo)
		}
	}
	slices.SortFunc(bare, compareMissing)
	var findings []Finding
	for _, repo := range bare {
		findings = append(findings, Finding{
			ID:     findingID(KindMissing, repo.RepoID),
			Kind:   KindMissing,
			RepoID: repo.RepoID,
			Text:   missingSentence(repo),
		})
	}
	return findings
}

func compareMissing(a, b Repo) int {
	return cmp.Or(
		cmp.Compare(b.Sessions30d, a.Sessions30d),
		compareTrueFirst(a.HasAutomation(), b.HasAutomation()),
		strings.Compare(a.RepoID, b.RepoID),
	)
}

func compareTrueFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	default:
		return 1
	}
}

func missingSentence(repo Repo) string {
	clause := ""
	if repo.HasAutomation() {
		clause = automationClause
	}
	return fmt.Sprintf(missingText, counted(repo.Sessions30d, claudeSessionNoun), clause)
}

// counted is n and the noun, in the plural unless n is one.
func counted(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return strconv.Itoa(n) + " " + noun
}

// findingID identifies a finding by what it is about, never by its numbers, so
// that it stays the same when the report is rebuilt.
func findingID(kind Kind, subject ...string) string {
	key := strings.Join(append([]string{string(kind)}, subject...), "\x00")
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])[:idLength]
}
