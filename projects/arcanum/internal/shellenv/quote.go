package shellenv

import (
	"regexp"
	"strings"
)

// shellSafeWord matches values no shell gives a special meaning to.
var shellSafeWord = regexp.MustCompile(`^[A-Za-z0-9_@+:,./-]+$`)

// shellQuoteEscaper moves single quotes and backslashes outside the quoted
// text. POSIX only needs that for the quote, but fish also treats a backslash
// as an escape inside single quotes.
var shellQuoteEscaper = strings.NewReplacer(`'`, `'\''`, `\`, `'\\'`)

// Quote returns value as one literal shell word, for commands built as strings.
// Unquoted, a native Windows path reaches Git Bash as a run of escapes:
// C:\Users\jane arrives as C:Usersjane.
//
// Values made only of safe characters are returned unchanged. Keep it in step
// with shellQuote in src/app/lib/cantripPalette.ts, which expands terminal
// cantrips.
func Quote(value string) string {
	if shellSafeWord.MatchString(value) {
		return value
	}
	return "'" + shellQuoteEscaper.Replace(value) + "'"
}
