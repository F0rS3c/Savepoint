package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// GitResult captures the full outcome of a git CLI invocation.
type GitResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
	Command  string
}

// GitCheckResult reports whether the system git CLI is available.
type GitCheckResult struct {
	Available   bool   `json:"available"`
	Version     string `json:"version"`
	Path        string `json:"path"`
	Error       string `json:"error"`
	DownloadURL string `json:"downloadUrl"`
}

const gitDownloadURL = "https://git-scm.com/downloads"

// CheckGitAvailable verifies that git is installed and reachable on PATH.
func CheckGitAvailable() GitCheckResult {
	path, err := exec.LookPath("git")
	if err != nil {
		return GitCheckResult{
			Available:   false,
			Error:       fmt.Sprintf("Git was not found on your system PATH (%v). Install Git for Windows and restart Savepoint.", err),
			DownloadURL: gitDownloadURL,
		}
	}

	res := RunGit("", "--version")
	if res.ExitCode != 0 {
		msg := strings.TrimSpace(res.Stderr)
		if msg == "" {
			msg = "git --version failed to execute"
		}
		return GitCheckResult{
			Available:   false,
			Path:        path,
			Error:       fmt.Sprintf("Git was found at %s but failed to run: %s", path, msg),
			DownloadURL: gitDownloadURL,
		}
	}

	return GitCheckResult{
		Available:   true,
		Version:     strings.TrimSpace(res.Stdout),
		Path:        path,
		DownloadURL: gitDownloadURL,
	}
}

// FormatGitCommand builds a readable representation of an explicit git argument slice.
func FormatGitCommand(args ...string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, "git")
	for _, arg := range args {
		if arg == "" || strings.ContainsAny(arg, " \t\n\"'") {
			escaped := strings.ReplaceAll(arg, `"`, `\"`)
			parts = append(parts, `"`+escaped+`"`)
		} else {
			parts = append(parts, arg)
		}
	}
	return strings.Join(parts, " ")
}

// RunGit executes git in repoPath with explicit argument slices.
func RunGit(repoPath string, args ...string) GitResult {
	return runGit(repoPath, "", nil, "", args...)
}

// RunGitWithStdin executes git in repoPath with explicit argument slices and stdin data.
func RunGitWithStdin(repoPath string, stdin string, args ...string) GitResult {
	return runGit(repoPath, stdin, nil, "", args...)
}

// RunGitWithEnv executes git with extra environment variables and secret redaction.
func RunGitWithEnv(repoPath string, extraEnv []string, redactSecret string, args ...string) GitResult {
	return runGit(repoPath, "", extraEnv, redactSecret, args...)
}

func runGit(repoPath string, stdin string, extraEnv []string, redactSecret string, args ...string) GitResult {
	cmd := exec.Command("git", args...)
	if repoPath != "" {
		cmd.Dir = repoPath
	}
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	// Prevent console window flash on Windows GUI builds.
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}

	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	err := cmd.Run()
	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
			if stderrBuf.Len() == 0 {
				stderrBuf.WriteString(err.Error())
			}
		}
	}

	stdout := stdoutBuf.String()
	stderr := strings.TrimSpace(stderrBuf.String())
	if redactSecret != "" {
		stdout = strings.ReplaceAll(stdout, redactSecret, "•••")
		stderr = strings.ReplaceAll(stderr, redactSecret, "•••")
	}

	return GitResult{
		Stdout:   stdout,
		Stderr:   stderr,
		ExitCode: exitCode,
		Command:  FormatGitCommand(args...),
	}
}

// FormatGitError builds a user-facing error with plain language and git stderr.
func FormatGitError(action string, res GitResult) error {
	stderr := strings.TrimSpace(res.Stderr)
	if stderr == "" {
		stderr = strings.TrimSpace(res.Stdout)
	}
	if stderr == "" {
		stderr = "Git did not return any error output. Check that the repository is valid and not locked by another process."
	}
	return fmt.Errorf("%s failed: %s", action, stderr)
}
