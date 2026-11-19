package main

import (
	"fmt"
	"net/url"
	"strings"
)

// IdentityInfo describes the git author identity and GitHub noreply guard state.
type IdentityInfo struct {
	Name              string `json:"name"`
	Email             string `json:"email"`
	IsNoreply         bool   `json:"isNoreply"`
	Warning           string `json:"warning"`
	SuggestedUsername string `json:"suggestedUsername"`
	Command           string `json:"command"`
}

// GetRepoIdentity reads user.name, user.email, and suggests a GitHub username from remotes.
func GetRepoIdentity(repoPath string) IdentityInfo {
	nameRes := RunGit(repoPath, "config", "user.name")
	emailRes := RunGit(repoPath, "config", "user.email")

	name := strings.TrimSpace(nameRes.Stdout)
	email := strings.TrimSpace(emailRes.Stdout)

	isNoreply := strings.HasSuffix(strings.ToLower(email), "@users.noreply.github.com")
	warning := ""
	if !isNoreply {
		if email == "" {
			warning = "No git user.email is set. Configure a GitHub noreply email before committing."
		} else {
			warning = "This commit will publish your real email"
		}
	}

	suggestedUser := extractGitHubUsername(repoPath)

	return IdentityInfo{
		Name:              name,
		Email:             email,
		IsNoreply:         isNoreply,
		Warning:           warning,
		SuggestedUsername: suggestedUser,
		Command:           FormatGitCommand("config", "user.email"),
	}
}

// SetRepoNoreplyIdentity sets the repo-local user.email to a GitHub noreply address.
func SetRepoNoreplyIdentity(repoPath, username, githubID string) (string, error) {
	username = strings.TrimSpace(username)
	githubID = strings.TrimSpace(githubID)
	if username == "" {
		return "", fmt.Errorf("GitHub username is required")
	}

	var noreplyEmail string
	if githubID != "" {
		noreplyEmail = fmt.Sprintf("%s+%s@users.noreply.github.com", githubID, username)
	} else {
		noreplyEmail = fmt.Sprintf("%s@users.noreply.github.com", username)
	}

	res := RunGit(repoPath, "config", "user.email", noreplyEmail)
	if res.ExitCode != 0 {
		return res.Command, FormatGitError("Setting repo-local noreply email", res)
	}
	return res.Command, nil
}

func extractGitHubUsername(repoPath string) string {
	res := RunGit(repoPath, "remote", "-v")
	if res.ExitCode != 0 {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(res.Stdout, "\r\n", "\n"), "\n")
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		rawURL := fields[1]
		if user := parseGitHubUserFromURL(rawURL); user != "" {
			return user
		}
	}
	return ""
}

func parseGitHubUserFromURL(rawURL string) string {
	// Handle SCP-like syntax: git@github.com:username/repo.git
	if strings.HasPrefix(rawURL, "git@github.com:") {
		rest := strings.TrimPrefix(rawURL, "git@github.com:")
		parts := strings.Split(rest, "/")
		if len(parts) >= 2 && parts[0] != "" {
			return parts[0]
		}
		return ""
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	if !strings.EqualFold(u.Hostname(), "github.com") {
		return ""
	}
	trimmed := strings.Trim(u.Path, "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) >= 2 && parts[0] != "" {
		return parts[0]
	}
	return ""
}
