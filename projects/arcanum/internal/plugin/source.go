package plugin

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

const (
	githubHost     = "github.com"
	schemeSep      = "://"
	sshScheme      = "ssh"
	gitSuffix      = ".git"
	refSep         = "@"
	githubCloneURL = "https://" + githubHost + "/%s" + gitSuffix
)

// shorthandRe matches GitHub shorthand like "org/repo" or "org/repo@ref".
var shorthandRe = regexp.MustCompile(`^([^/]+/[^/@]+)(?:@(.+))?$`)

// scpSourceRe splits an scp-like git source: "user@host:" and the path.
var scpSourceRe = regexp.MustCompile(`^([A-Za-z0-9._-]+@([A-Za-z0-9._-]+):)(.*)$`)

// repoSegmentRe limits the owner and repository names placed in an API path.
var repoSegmentRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// userinfoRe finds the userinfo of any URL inside a longer text.
var userinfoRe = regexp.MustCompile(`((?:https?|git|ssh)://)[^/\s"']*@`)

// parseSource splits an install source into a clone URL and an optional ref.
func parseSource(source string) (cloneURL, ref string, err error) {
	if source == "" {
		return "", "", fmt.Errorf("empty source")
	}
	if m := scpSourceRe.FindStringSubmatch(source); m != nil {
		path, ref := cutRef(m[3])
		return m[1] + path, ref, nil
	}
	if strings.Contains(source, schemeSep) {
		return splitURLRef(source)
	}
	if m := shorthandRe.FindStringSubmatch(source); m != nil {
		return fmt.Sprintf(githubCloneURL, m[1]), m[2], nil
	}
	return "", "", fmt.Errorf("invalid source format: %q", source)
}

// cutRef splits "path@ref" at the last "@".
func cutRef(path string) (string, string) {
	idx := strings.LastIndex(path, refSep)
	if idx <= 0 {
		return path, ""
	}
	return path[:idx], path[idx+1:]
}

// splitURLRef takes a ref from the path of a URL, never from its userinfo.
func splitURLRef(source string) (string, string, error) {
	u, err := url.Parse(source)
	if err != nil {
		// The parse error quotes the whole source, which may hold a password.
		return "", "", errors.New("invalid source URL")
	}
	path, ref := cutRef(u.Path)
	if path == u.Path {
		return source, "", nil
	}
	u.Path, u.RawPath = path, ""
	return u.String(), ref, nil
}

func hostAndPath(cloneURL string) (string, string) {
	if m := scpSourceRe.FindStringSubmatch(cloneURL); m != nil {
		return m[2], m[3]
	}
	u, err := url.Parse(cloneURL)
	if err != nil {
		return "", ""
	}
	return u.Hostname(), u.Path
}

// githubRepo returns the owner and repository of a github.com clone URL. Any
// other host is refused, so that its releases are never looked up on GitHub.
func githubRepo(cloneURL string) (org, repo string, ok bool) {
	host, path := hostAndPath(cloneURL)
	if host != githubHost {
		return "", "", false
	}
	parts := strings.Split(strings.TrimSuffix(strings.Trim(path, "/"), gitSuffix), "/")
	if len(parts) != 2 || !isRepoSegment(parts[0]) || !isRepoSegment(parts[1]) {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func isRepoSegment(s string) bool {
	return s != "." && s != ".." && repoSegmentRe.MatchString(s)
}

// recordableURL removes credentials from a URL before it is written to disk. An
// ssh URL keeps its user name, without which it cannot be cloned again.
func recordableURL(cloneURL string) string {
	if !strings.Contains(cloneURL, schemeSep) {
		return cloneURL
	}
	u, err := url.Parse(cloneURL)
	if err != nil {
		return redactText(cloneURL)
	}
	if u.User == nil {
		return cloneURL
	}
	if u.Scheme == sshScheme {
		u.User = url.User(u.User.Username())
	} else {
		u.User = nil
	}
	return u.String()
}

func redactText(text string) string {
	return userinfoRe.ReplaceAllString(text, "$1")
}

// redactedError hides URL credentials in the message of the error it wraps.
type redactedError struct{ err error }

func (e redactedError) Error() string { return redactText(e.err.Error()) }

func (e redactedError) Unwrap() error { return e.err }

func redact(err error) error {
	if err == nil {
		return nil
	}
	return redactedError{err}
}
