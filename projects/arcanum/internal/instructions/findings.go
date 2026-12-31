package instructions

import (
	"context"
	"strings"
)

// rule finds one sort of problem in a report.
type rule func(context.Context, Report) []Finding

// rules returns every rule, in the order their findings are listed.
func rules() []rule {
	return []rule{whole(missingRule), whole(wrongToolRule), whole(weightRule), brokenFindings, driftFindings, riskFindings}
}

// whole is a rule that reads no files and so is not stopped part-way.
func whole(find func(Report) []Finding) rule {
	return func(_ context.Context, r Report) []Finding { return find(r) }
}

// Evaluate runs every rule on the report. The same report gives the same
// findings, with the same IDs, in the same order. It stops once ctx is done, and
// the findings are then incomplete.
func Evaluate(ctx context.Context, r Report) []Finding {
	findings := []Finding{}
	for _, find := range rules() {
		if ctx.Err() != nil {
			break
		}
		findings = append(findings, find(ctx, r)...)
	}
	return findings
}

// keyedFinding builds a finding with a key that tells apart the findings of one
// kind on one file or repository.
func keyedFinding(kind Kind, fileID, repoID, key, text string) Finding {
	return Finding{
		ID:     findingID(kind, fileID, repoID, key),
		Kind:   kind,
		FileID: fileID,
		RepoID: repoID,
		Text:   text,
	}
}

// fileFinding is a finding about one file.
func fileFinding(kind Kind, f File, key, text string) Finding {
	return keyedFinding(kind, f.ID, f.RepoID, key, text)
}

// shownName is how a finding's text names a file.
func shownName(f File) string {
	if f.RepoID != "" {
		return f.Name
	}
	return f.Dir + "/" + f.Name
}

// readText returns the file's content with "\n" line ends, and false for a file
// whose content is not served.
func readText(f File) (string, bool) {
	if !f.Readable() {
		return "", false
	}
	data, _, err := f.Read()
	if err != nil {
		return "", false
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n"), true
}
