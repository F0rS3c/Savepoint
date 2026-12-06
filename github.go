package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zalando/go-keyring"
)

const keyringService = "Savepoint"

// GitHubAccount holds public profile metadata (never the token).
type GitHubAccount struct {
	Login     string `json:"login"`
	AvatarURL string `json:"avatarUrl"`
	HTMLURL   string `json:"htmlUrl"`
}

// GitHubStatus reports the current GitHub connection state.
type GitHubStatus struct {
	Connected            bool           `json:"connected"`
	Expired              bool           `json:"expired"`
	DeviceFlowConfigured bool           `json:"deviceFlowConfigured"`
	Account              *GitHubAccount `json:"account,omitempty"`
	Error                string         `json:"error,omitempty"`
}

// DeviceCodeResponse holds GitHub's device flow code and verification URL.
type DeviceCodeResponse struct {
	DeviceCode      string `json:"deviceCode"`
	UserCode        string `json:"userCode"`
	VerificationURI string `json:"verificationUri"`
	ExpiresIn       int    `json:"expiresIn"`
	Interval        int    `json:"interval"`
}

// DevicePollResult reports the outcome of one device-flow poll.
type DevicePollResult struct {
	Status   string         `json:"status"` // authorized, pending, slow_down, expired, denied
	Interval int            `json:"interval,omitempty"`
	Message  string         `json:"message,omitempty"`
	Account  *GitHubAccount `json:"account,omitempty"`
}

// GitHubRepoResponse holds created repository metadata from POST /user/repos.
type GitHubRepoResponse struct {
	Name     string `json:"name"`
	FullName string `json:"fullName"`
	CloneURL string `json:"cloneUrl"`
	HTMLURL  string `json:"htmlUrl"`
	Private  bool   `json:"private"`
}

var ghHTTPClient = &http.Client{Timeout: 20 * time.Second}

func githubAccountFilePath() (string, error) {
	dir, err := getAppDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "github_account.json"), nil
}

func saveGitHubAccountMeta(acct GitHubAccount) error {
	p, err := githubAccountFilePath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(acct, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

func loadGitHubAccountMeta() (*GitHubAccount, error) {
	p, err := githubAccountFilePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil, nil
	}
	var acct GitHubAccount
	if err := json.Unmarshal(data, &acct); err != nil {
		return nil, err
	}
	if acct.Login == "" {
		return nil, nil
	}
	return &acct, nil
}

// LoadGitHubConnection reads account metadata and retrieves the token from Windows Credential Manager.
func LoadGitHubConnection() (*GitHubAccount, string, error) {
	acct, err := loadGitHubAccountMeta()
	if err != nil || acct == nil {
		return nil, "", err
	}
	token, err := keyring.Get(keyringService, acct.Login)
	if err != nil {
		return acct, "", err
	}
	return acct, strings.TrimSpace(token), nil
}

// SaveGitHubConnection stores the token in Windows Credential Manager and public profile in github_account.json.
func SaveGitHubConnection(acct GitHubAccount, token string) error {
	if err := keyring.Set(keyringService, acct.Login, strings.TrimSpace(token)); err != nil {
		return fmt.Errorf("could not store GitHub token in Windows Credential Manager: %w", err)
	}
	return saveGitHubAccountMeta(acct)
}

// DisconnectGitHubAccount removes the token from Credential Manager and clears cached account metadata.
func DisconnectGitHubAccount() error {
	acct, _ := loadGitHubAccountMeta()
	if acct != nil && acct.Login != "" {
		_ = keyring.Delete(keyringService, acct.Login)
	}
	if p, err := githubAccountFilePath(); err == nil {
		_ = os.Remove(p)
	}
	return nil
}

// FetchGitHubUser validates a token via GET https://api.github.com/user.
func FetchGitHubUser(token string) (GitHubAccount, int, error) {
	req, err := http.NewRequest(http.MethodGet, "https://api.github.com/user", nil)
	if err != nil {
		return GitHubAccount{}, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Savepoint/"+Version)

	resp, err := ghHTTPClient.Do(req)
	if err != nil {
		return GitHubAccount{}, 0, fmt.Errorf("could not reach api.github.com: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if resp.StatusCode == http.StatusUnauthorized {
		return GitHubAccount{}, resp.StatusCode, fmt.Errorf("GitHub rejected that token — check it has repo access and hasn't expired.")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return GitHubAccount{}, resp.StatusCode, fmt.Errorf("GitHub API returned HTTP %d: %s", resp.StatusCode, extractGitHubErrorMessage(body))
	}

	var raw struct {
		Login     string `json:"login"`
		AvatarURL string `json:"avatar_url"`
		HTMLURL   string `json:"html_url"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return GitHubAccount{}, resp.StatusCode, fmt.Errorf("could not parse GitHub user response: %w", err)
	}
	return GitHubAccount{
		Login:     raw.Login,
		AvatarURL: raw.AvatarURL,
		HTMLURL:   raw.HTMLURL,
	}, resp.StatusCode, nil
}

// ConnectGitHubPAT validates and stores a Personal Access Token.
func ConnectGitHubPAT(token string) (GitHubAccount, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return GitHubAccount{}, fmt.Errorf("Please enter a GitHub personal access token.")
	}
	acct, _, err := FetchGitHubUser(token)
	if err != nil {
		return GitHubAccount{}, err
	}
	if err := SaveGitHubConnection(acct, token); err != nil {
		return GitHubAccount{}, err
	}
	return acct, nil
}

// StartDeviceFlow initiates GitHub OAuth device flow (`POST https://github.com/login/device/code`).
func StartDeviceFlow() (DeviceCodeResponse, error) {
	if strings.TrimSpace(GitHubClientID) == "" {
		return DeviceCodeResponse{}, fmt.Errorf("Device flow not configured — use a token instead")
	}
	form := url.Values{}
	form.Set("client_id", GitHubClientID)
	form.Set("scope", "repo")

	req, err := http.NewRequest(http.MethodPost, "https://github.com/login/device/code", strings.NewReader(form.Encode()))
	if err != nil {
		return DeviceCodeResponse{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := ghHTTPClient.Do(req)
	if err != nil {
		return DeviceCodeResponse{}, fmt.Errorf("could not reach github.com: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return DeviceCodeResponse{}, fmt.Errorf("GitHub device flow failed (HTTP %d): %s", resp.StatusCode, extractGitHubErrorMessage(body))
	}

	var parsed struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURI string `json:"verification_uri"`
		ExpiresIn       int    `json:"expires_in"`
		Interval        int    `json:"interval"`
		Error           string `json:"error"`
		ErrorDesc       string `json:"error_description"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return DeviceCodeResponse{}, err
	}
	if parsed.Error != "" {
		return DeviceCodeResponse{}, fmt.Errorf("%s: %s", parsed.Error, parsed.ErrorDesc)
	}
	if parsed.Interval <= 0 {
		parsed.Interval = 5
	}
	return DeviceCodeResponse{
		DeviceCode:      parsed.DeviceCode,
		UserCode:        parsed.UserCode,
		VerificationURI: parsed.VerificationURI,
		ExpiresIn:       parsed.ExpiresIn,
		Interval:        parsed.Interval,
	}, nil
}

// PollDeviceFlow polls `POST https://github.com/login/oauth/access_token`.
func PollDeviceFlow(deviceCode string) (DevicePollResult, error) {
	if strings.TrimSpace(GitHubClientID) == "" {
		return DevicePollResult{}, fmt.Errorf("Device flow not configured — use a token instead")
	}
	form := url.Values{}
	form.Set("client_id", GitHubClientID)
	form.Set("device_code", deviceCode)
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:device_code")

	req, err := http.NewRequest(http.MethodPost, "https://github.com/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return DevicePollResult{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := ghHTTPClient.Do(req)
	if err != nil {
		return DevicePollResult{}, fmt.Errorf("could not reach github.com: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	var parsed struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
		ErrorDesc   string `json:"error_description"`
		Interval    int    `json:"interval"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return DevicePollResult{}, err
	}

	switch parsed.Error {
	case "":
		if parsed.AccessToken == "" {
			return DevicePollResult{Status: "pending", Message: "Waiting for authorization…"}, nil
		}
		acct, _, uErr := FetchGitHubUser(parsed.AccessToken)
		if uErr != nil {
			return DevicePollResult{}, uErr
		}
		if sErr := SaveGitHubConnection(acct, parsed.AccessToken); sErr != nil {
			return DevicePollResult{}, sErr
		}
		return DevicePollResult{
			Status:  "authorized",
			Message: "Connected as " + acct.Login,
			Account: &acct,
		}, nil
	case "authorization_pending":
		return DevicePollResult{Status: "pending", Message: "Waiting for GitHub authorization…"}, nil
	case "slow_down":
		iv := parsed.Interval
		if iv <= 0 {
			iv = 10
		}
		return DevicePollResult{Status: "slow_down", Interval: iv, Message: "Slowing poll interval…"}, nil
	case "expired_token":
		return DevicePollResult{Status: "expired", Message: "Device code expired — restart authorization."}, nil
	case "access_denied":
		return DevicePollResult{Status: "denied", Message: "Authorization was denied on GitHub."}, nil
	default:
		return DevicePollResult{}, fmt.Errorf("GitHub device flow error (%s): %s", parsed.Error, parsed.ErrorDesc)
	}
}

// CreateGitHubRepo creates a new repository via `POST https://api.github.com/user/repos`.
func CreateGitHubRepo(name, description string, private bool) (GitHubRepoResponse, int, error) {
	_, token, err := LoadGitHubConnection()
	if err != nil || token == "" {
		return GitHubRepoResponse{}, http.StatusUnauthorized, fmt.Errorf("No connected GitHub account found. Connect GitHub first.")
	}

	payload := map[string]interface{}{
		"name":        name,
		"description": description,
		"private":     private,
		"auto_init":   false,
	}
	bodyBytes, _ := json.Marshal(payload)

	req, err := http.NewRequest(http.MethodPost, "https://api.github.com/user/repos", bytes.NewReader(bodyBytes))
	if err != nil {
		return GitHubRepoResponse{}, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Savepoint/"+Version)

	resp, err := ghHTTPClient.Do(req)
	if err != nil {
		return GitHubRepoResponse{}, 0, fmt.Errorf("could not reach api.github.com: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if resp.StatusCode == http.StatusUnauthorized {
		return GitHubRepoResponse{}, resp.StatusCode, fmt.Errorf("GitHub session expired — please reconnect your GitHub account.")
	}
	if resp.StatusCode == http.StatusUnprocessableEntity {
		return GitHubRepoResponse{}, resp.StatusCode, fmt.Errorf("You already have a repo named %s — pick another name or open it on GitHub", name)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return GitHubRepoResponse{}, resp.StatusCode, fmt.Errorf("Could not create GitHub repo (HTTP %d): %s", resp.StatusCode, extractGitHubErrorMessage(respBody))
	}

	var out struct {
		Name     string `json:"name"`
		FullName string `json:"full_name"`
		CloneURL string `json:"clone_url"`
		HTMLURL  string `json:"html_url"`
		Private  bool   `json:"private"`
	}
	if err := json.Unmarshal(respBody, &out); err != nil {
		return GitHubRepoResponse{}, resp.StatusCode, err
	}
	return GitHubRepoResponse{
		Name:     out.Name,
		FullName: out.FullName,
		CloneURL: out.CloneURL,
		HTMLURL:  out.HTMLURL,
		Private:  out.Private,
	}, resp.StatusCode, nil
}

// RunGitWithAuth executes git with an ephemeral GIT_ASKPASS helper script and SAVEPOINT_GH_TOKEN
// in the child environment so the token never appears in process arguments or logs.
func RunGitWithAuth(repoPath, token string, args ...string) GitResult {
	if strings.TrimSpace(token) == "" {
		return RunGit(repoPath, args...)
	}

	tmpFile, err := os.CreateTemp("", "sp-askpass-*.cmd")
	if err != nil {
		return GitResult{
			ExitCode: -1,
			Stderr:   fmt.Sprintf("could not create askpass helper: %v", err),
			Command:  FormatGitCommand(args...),
		}
	}
	askpassPath := tmpFile.Name()
	script := "@echo off\r\n" +
		"echo %~1 | findstr /I \"Username\" >nul\r\n" +
		"if %errorlevel%==0 (\r\n" +
		"  echo x-access-token\r\n" +
		") else (\r\n" +
		"  echo %SAVEPOINT_GH_TOKEN%\r\n" +
		")\r\n"
	_, _ = tmpFile.WriteString(script)
	_ = tmpFile.Close()
	defer os.Remove(askpassPath)

	extraEnv := []string{
		"GIT_ASKPASS=" + askpassPath,
		"SAVEPOINT_GH_TOKEN=" + token,
		"GIT_TERMINAL_PROMPT=0",
	}
	return RunGitWithEnv(repoPath, extraEnv, token, args...)
}

func extractGitHubErrorMessage(body []byte) string {
	var parsed struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &parsed); err == nil && parsed.Message != "" {
		return parsed.Message
	}
	return "GitHub returned an error"
}
