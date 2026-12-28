package git

import (
	"fmt"
	"net/url"
	"strings"
)

// IsGitHubRemote returns true if the origin remote URL points to github.com.
func IsGitHubRemote(repoPath string) bool {
	out, err := runner.Run(repoPath, gitSubcmdRemote, gitSubcmdRemoteGetURL, remoteOrigin)
	if err != nil {
		return false
	}
	url := strings.ToLower(strings.TrimSpace(out))
	return strings.Contains(url, "github.com")
}

// GetRepoFullName returns the "owner/repo" from the GitHub origin remote URL.
// Returns empty string if the repo is not a GitHub repo.
func GetRepoFullName(repoPath string) string {
	out, err := runner.Run(repoPath, gitSubcmdRemote, gitSubcmdRemoteGetURL, remoteOrigin)
	if err != nil {
		return ""
	}
	url := strings.TrimSpace(out)

	// SSH format: git@github.com:owner/repo.git
	if idx := strings.Index(url, "github.com:"); idx >= 0 {
		name := url[idx+len("github.com:"):]
		return strings.TrimSuffix(name, ".git")
	}
	// HTTPS format: https://github.com/owner/repo.git
	if idx := strings.Index(url, "github.com/"); idx >= 0 {
		name := url[idx+len("github.com/"):]
		return strings.TrimSuffix(name, ".git")
	}
	return ""
}

// GetRemoteURL returns the origin remote URL for the repository.
func GetRemoteURL(repoPath string) (string, error) {
	out, err := runner.Run(repoPath, gitSubcmdRemote, gitSubcmdRemoteGetURL, remoteOrigin)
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
func SetRemoteURL(repoPath, remoteName, newURL string) error {
	out, err := runner.Run(repoPath, gitSubcmdRemote, "set-url", remoteName, newURL)
	if err != nil {
		return fmt.Errorf("setting remote URL: %s: %s", err, out)
	}
	return nil
}

// SwitchOriginToSSH converts the origin remote from HTTPS to SSH and returns the new URL.
func SwitchOriginToSSH(repoPath string) (string, error) {
	currentURL, err := GetRemoteURL(repoPath)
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

	if err := SetRemoteURL(repoPath, remoteOrigin, sshURL); err != nil {
		return "", err
	}

	return sshURL, nil
}
