package git

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// RemoteProtocol is how a remote URL reaches its host.
type RemoteProtocol string

const (
	ProtocolSSH     RemoteProtocol = "ssh"
	ProtocolHTTPS   RemoteProtocol = "https"
	ProtocolUnknown RemoteProtocol = "unknown"
)

// gitHubPrefixes are what comes before "owner/repo" in a GitHub remote URL, in
// its SSH (git@github.com:owner/repo.git) and URL (https://github.com/owner/repo.git)
// forms.
var gitHubPrefixes = []string{"github.com:", "github.com/"}

// IsGitHubURL reports whether a remote URL points at GitHub. It accepts
// spellings that GitHubFullName cannot read a name from, such as an SSH host
// alias (git@github.com-work:owner/repo) or a capitalised host.
func IsGitHubURL(remoteURL string) bool {
	return strings.Contains(strings.ToLower(remoteURL), "github.com")
}

// GitHubFullName returns the "owner/repo" a GitHub remote URL points to, or ""
// when the URL is not a GitHub one.
func GitHubFullName(remoteURL string) string {
	for _, prefix := range gitHubPrefixes {
		if _, name, found := strings.Cut(remoteURL, prefix); found {
			return strings.TrimSuffix(name, ".git")
		}
	}
	return ""
}

// GetRepoFullName returns the "owner/repo" from the GitHub origin remote URL.
// Returns empty string if the repo is not a GitHub repo.
func GetRepoFullName(ctx context.Context, repoPath string) string {
	remoteURL, err := GetRemoteURL(ctx, repoPath)
	if err != nil {
		return ""
	}
	return GitHubFullName(remoteURL)
}

// GetRemoteURL returns the origin remote URL for the repository.
func GetRemoteURL(ctx context.Context, repoPath string) (string, error) {
	out, err := run(ctx, repoPath, gitSubcmdRemote, gitSubcmdRemoteGetURL, remoteOrigin)
	if err != nil {
		return "", fmt.Errorf("getting remote URL: %w", err)
	}
	return strings.TrimSpace(out), nil
}

// DetectProtocol classifies a remote URL as SSH, HTTPS, or unknown.
func DetectProtocol(remoteURL string) RemoteProtocol {
	switch {
	case strings.HasPrefix(remoteURL, "https://") || strings.HasPrefix(remoteURL, "http://"):
		return ProtocolHTTPS
	case strings.HasPrefix(remoteURL, "git@") || strings.HasPrefix(remoteURL, "ssh://"):
		return ProtocolSSH
	default:
		return ProtocolUnknown
	}
}

// ConvertHTTPSToSSH converts an HTTPS remote URL to its scp-like SSH form.
func ConvertHTTPSToSSH(httpsURL string) (string, error) {
	if !strings.HasPrefix(httpsURL, "https://") && !strings.HasPrefix(httpsURL, "http://") {
		return "", fmt.Errorf("not an HTTPS URL: %s", httpsURL)
	}

	parsed, err := url.Parse(httpsURL)
	if err != nil {
		return "", fmt.Errorf("parsing URL: %w", err)
	}

	host := parsed.Hostname()
	path := strings.TrimPrefix(parsed.Path, "/")
	if path == "" {
		return "", fmt.Errorf("URL has no path: %s", httpsURL)
	}

	return fmt.Sprintf("git@%s:%s", host, path), nil
}

// SetRemoteURL updates the URL of the named remote.
func SetRemoteURL(ctx context.Context, repoPath, remoteName, newURL string) error {
	out, err := run(ctx, repoPath, gitSubcmdRemote, "set-url", remoteName, newURL)
	if err != nil {
		return fmt.Errorf("setting remote URL: %w: %s", err, out)
	}
	return nil
}

// SwitchOriginToSSH converts the origin remote from HTTPS to SSH and returns the new URL.
func SwitchOriginToSSH(ctx context.Context, repoPath string) (string, error) {
	currentURL, err := GetRemoteURL(ctx, repoPath)
	if err != nil {
		return "", err
	}

	protocol := DetectProtocol(currentURL)
	switch protocol {
	case ProtocolSSH:
		return "", fmt.Errorf("remote is already using SSH: %s", currentURL)
	case ProtocolUnknown:
		return "", fmt.Errorf("unrecognized remote URL format: %s", currentURL)
	case ProtocolHTTPS:
		// proceed with conversion
	}

	sshURL, err := ConvertHTTPSToSSH(currentURL)
	if err != nil {
		return "", err
	}

	if err := SetRemoteURL(ctx, repoPath, remoteOrigin, sshURL); err != nil {
		return "", err
	}

	return sshURL, nil
}
