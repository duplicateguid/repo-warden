package updater

import (
	"strconv"
	"strings"
)

type semanticVersion struct {
	major      int
	minor      int
	patch      int
	prerelease []string
}

// bareVersion returns version without surrounding space or a leading "v".
func bareVersion(version string) string {
	trimmed := strings.TrimSpace(version)
	return strings.TrimPrefix(strings.TrimPrefix(trimmed, "v"), "V")
}

func isNewer(current, latest string) bool {
	currentVersion, ok := parseVersion(current)
	if !ok {
		return false
	}

	latestVersion, ok := parseVersion(latest)
	if !ok {
		return false
	}

	return compareVersions(currentVersion, latestVersion) < 0
}

func shouldSkipVersion(version string) bool {
	trimmed := strings.TrimSpace(version)
	return trimmed == "" || trimmed == devVersion
}

func parseVersion(input string) (semanticVersion, bool) {
	trimmed := bareVersion(input)
	if trimmed == "" || trimmed == devVersion {
		return semanticVersion{}, false
	}

	core, prerelease := splitBuildAndPrerelease(trimmed)
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return semanticVersion{}, false
	}

	major, ok := parseNumericIdentifier(parts[0])
	if !ok {
		return semanticVersion{}, false
	}
	minor, ok := parseNumericIdentifier(parts[1])
	if !ok {
		return semanticVersion{}, false
	}
	patch, ok := parseNumericIdentifier(parts[2])
	if !ok {
		return semanticVersion{}, false
	}

	version := semanticVersion{major: major, minor: minor, patch: patch}
	if prerelease == "" {
		return version, true
	}

	identifiers := strings.Split(prerelease, ".")
	for _, identifier := range identifiers {
		if !validPrereleaseIdentifier(identifier) {
			return semanticVersion{}, false
		}
	}
	version.prerelease = identifiers

	return version, true
}

func splitBuildAndPrerelease(version string) (string, string) {
	withoutBuild := version
	if index := strings.Index(withoutBuild, "+"); index >= 0 {
		withoutBuild = withoutBuild[:index]
	}

	if index := strings.Index(withoutBuild, "-"); index >= 0 {
		return withoutBuild[:index], withoutBuild[index+1:]
	}

	return withoutBuild, ""
}

func parseNumericIdentifier(value string) (int, bool) {
	if !validNumericIdentifier(value) {
		return 0, false
	}

	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 0 {
		return 0, false
	}

	return parsed, true
}

func validNumericIdentifier(value string) bool {
	if value == "" {
		return false
	}
	if len(value) > 1 && value[0] == '0' {
		return false
	}

	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}

	return true
}

func validPrereleaseIdentifier(value string) bool {
	if value == "" {
		return false
	}
	if numericPrereleaseIdentifier(value) {
		return true
	}

	for _, character := range value {
		if (character >= '0' && character <= '9') || (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z') || character == '-' {
			continue
		}
		return false
	}

	return true
}

func compareVersions(current, latest semanticVersion) int {
	if current.major != latest.major {
		return compareInts(current.major, latest.major)
	}
	if current.minor != latest.minor {
		return compareInts(current.minor, latest.minor)
	}
	if current.patch != latest.patch {
		return compareInts(current.patch, latest.patch)
	}

	return comparePrerelease(current.prerelease, latest.prerelease)
}

func comparePrerelease(current, latest []string) int {
	if len(current) == 0 && len(latest) == 0 {
		return 0
	}
	if len(current) == 0 {
		return 1
	}
	if len(latest) == 0 {
		return -1
	}

	limit := len(current)
	if len(latest) < limit {
		limit = len(latest)
	}

	for index := 0; index < limit; index++ {
		result := comparePrereleaseIdentifier(current[index], latest[index])
		if result != 0 {
			return result
		}
	}

	return compareInts(len(current), len(latest))
}

func comparePrereleaseIdentifier(current, latest string) int {
	currentNumeric := numericPrereleaseIdentifier(current)
	latestNumeric := numericPrereleaseIdentifier(latest)

	switch {
	case currentNumeric && latestNumeric:
		currentNumber, _ := strconv.Atoi(current)
		latestNumber, _ := strconv.Atoi(latest)
		return compareInts(currentNumber, latestNumber)
	case currentNumeric:
		return -1
	case latestNumeric:
		return 1
	default:
		return strings.Compare(current, latest)
	}
}

func numericPrereleaseIdentifier(value string) bool {
	return validNumericIdentifier(value)
}

func compareInts(current, latest int) int {
	switch {
	case current < latest:
		return -1
	case current > latest:
		return 1
	default:
		return 0
	}
}
