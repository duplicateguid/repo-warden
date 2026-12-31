package pueue

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
)

// The versions whose command line, configuration and status JSON this package
// knows: minVersion and later, before endVersion.
var (
	minVersion = []int{4, 0, 0}
	endVersion = []int{4, 1, 0}
)

const supportedRange = ">=4.0.0, <4.1.0"

// versionLine is what `pueue --version` and `pueued --version` print. The last
// group is what follows the numbers, such as "-rc.1".
var versionLine = regexp.MustCompile(`^pueued? ((\d+)\.(\d+)\.(\d+)(\S*))\s*$`)

// Version returns the version of the installed pueue client. It fails with
// ErrNotInstalled without one, and with ErrUnsupportedVersion for one outside
// the supported range, whose version is still returned.
func (c *Client) Version(ctx context.Context) (string, error) {
	return c.versionOf(ctx, clientName)
}

func (c *Client) versionOf(ctx context.Context, name string) (string, error) {
	out, err := c.output(ctx, "", name, "--version")
	if err != nil {
		return "", err
	}
	version, ok := parseVersion(string(out))
	if !ok {
		return version, fmt.Errorf("%s: %w %q, need %s", name, ErrUnsupportedVersion, version, supportedRange)
	}
	return version, nil
}

// parseVersion returns the version in the output of --version, empty if it has
// none, and whether it is supported. A pre-release never is.
func parseVersion(out string) (version string, supported bool) {
	match := versionLine.FindStringSubmatch(out)
	if match == nil {
		return "", false
	}
	numbers := make([]int, 0, len(minVersion))
	for _, digits := range match[2:5] {
		n, err := strconv.Atoi(digits)
		if err != nil {
			return match[1], false
		}
		numbers = append(numbers, n)
	}
	supported = match[5] == "" &&
		slices.Compare(numbers, minVersion) >= 0 && slices.Compare(numbers, endVersion) < 0
	return match[1], supported
}
