package plugin

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"

	"udit.ca/arcanum/internal/boundedexec"
)

var (
	errNoReleaseAsset = errors.New("no matching release asset found")
	errAmbiguousAsset = errors.New("more than one release asset matches this platform")
)

const (
	// jqAssets prints one "name url" line for each asset of a release.
	jqAssets = `.assets[] | .name + " " + .browser_download_url`
	// jqNewestTagged picks the newest release whose tag has a prefix. It prints
	// the tag first, so that a release without assets is still reported.
	jqNewestTagged = `[.[] | select(.tag_name | startswith("%s"))][0] // empty | .tag_name, (` + jqAssets + `)`
)

// fetchReleaseAsset finds the asset to install for this platform: in the release
// tagged tag, otherwise in the newest release of the named plugin, otherwise in
// the repository's latest release.
func fetchReleaseAsset(ctx context.Context, kind pluginKind, org, repo, tag, pluginName string) (string, string, error) {
	out, err := releaseListing(ctx, kind, org+"/"+repo, tag, pluginName)
	if err != nil {
		return "", "", fmt.Errorf("fetching release: %w", err)
	}
	return pickAsset(kind, out)
}

func releaseListing(ctx context.Context, kind pluginKind, repo, tag, pluginName string) (string, error) {
	releases := "repos/" + repo + "/releases"
	if tag != "" {
		if err := validateGitRef(tag); err != nil {
			return "", err
		}
		return ghAPI(ctx, releases+"/tags/"+tag, jqAssets)
	}
	if pluginName != "" {
		if err := validatePluginName(pluginName); err != nil {
			return "", err
		}
		filter := fmt.Sprintf(jqNewestTagged, kind.tagPrefix+pluginName+"/")
		out, err := ghAPI(ctx, releases+"?per_page=100", filter)
		if err != nil || out != "" {
			return out, err
		}
	}
	return ghAPI(ctx, releases+"/latest", jqAssets)
}

// isNoRelease reports whether err, from fetchReleaseAsset, means going on
// without a release: there is none for this platform, or gh cannot say. A lookup
// that was stopped is neither, and gh is not asked again by another way.
func isNoRelease(err error) bool {
	return !errors.Is(err, errAmbiguousAsset) && !boundedexec.Interrupted(err)
}

func ghAPI(ctx context.Context, endpoint, filter string) (string, error) {
	out, err := runCommandFn(ctx, apiTimeout, "gh", "api", endpoint, "--jq", filter)
	return strings.TrimSpace(string(out)), err
}

// pickAsset returns the URL and name of the one asset of this kind and platform.
func pickAsset(kind pluginKind, listing string) (string, string, error) {
	suffix := fmt.Sprintf("-%s-%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	var urls, names []string
	for _, line := range strings.Split(listing, "\n") {
		name, assetURL, found := strings.Cut(line, " ")
		if found && strings.HasPrefix(name, kind.assetPrefix) && strings.HasSuffix(name, suffix) {
			urls, names = append(urls, assetURL), append(names, name)
		}
	}
	switch len(names) {
	case 0:
		return "", "", fmt.Errorf("%w for %s/%s", errNoReleaseAsset, runtime.GOOS, runtime.GOARCH)
	case 1:
		return urls[0], names[0], nil
	default:
		return "", "", fmt.Errorf("%w: %s", errAmbiguousAsset, strings.Join(names, ", "))
	}
}
