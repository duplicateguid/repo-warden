package plugin

import (
	"fmt"
	"regexp"
)

// releaseVersionRe matches the version forms compareSemver understands.
var releaseVersionRe = regexp.MustCompile(`^v?\d+(\.\d+){0,2}([-+].*)?$`)

// hostVersion is the running Arcanum version. Empty, or a non-release value such
// as "dev", disables minimum-version enforcement.
var hostVersion string

// SetHostVersion records the running Arcanum version so that plugins needing a
// newer one are refused.
func SetHostVersion(version string) {
	hostVersion = version
}

func checkHostVersion(name, minVersion string) error {
	if minVersion == "" {
		return nil
	}
	if !releaseVersionRe.MatchString(minVersion) {
		return fmt.Errorf("plugin %q has an invalid minArcanumVersion %q", name, minVersion)
	}
	if !releaseVersionRe.MatchString(hostVersion) || compareSemver(hostVersion, minVersion) >= 0 {
		return nil
	}
	return fmt.Errorf("plugin %q needs Arcanum %s or newer, this is %s", name, minVersion, hostVersion)
}
