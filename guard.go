package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const largeFileThresholdBytes = 10 * 1024 * 1024 // 10 MB

// GuardFinding represents a single blocker or warning found in staged changes.
type GuardFinding struct {
	Severity string `json:"severity"` // "blocker" or "warning"
	Rule     string `json:"rule"`
	File     string `json:"file"`
	Line     int    `json:"line,omitempty"`
	Excerpt  string `json:"excerpt,omitempty"`
	Detail   string `json:"detail"`
}

// GuardScanResult summarizes all blockers and warnings for staged changes.
type GuardScanResult struct {
	Clean        bool           `json:"clean"`
	HasBlockers  bool           `json:"hasBlockers"`
	HasWarnings  bool           `json:"hasWarnings"`
	BlockerCount int            `json:"blockerCount"`
	WarningCount int            `json:"warningCount"`
	Findings     []GuardFinding `json:"findings"`
	Command      string         `json:"command"`
}

var (
	rePrivateKey    = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----`)
	reGitHubToken   = regexp.MustCompile(`(ghp_|gho_|github_pat_)[A-Za-z0-9_]{8,}`)
	reAWSAccessKey  = regexp.MustCompile(`AKIA[0-9A-Z]{16}`)
	reGenericSecret = regexp.MustCompile(`(?i)(api[_-]?key|secret|token|password)\s*[:=]\s*['"]([^'"]{12,})['"]`)
)

// ScanStagedForGuard scans staged file names, sizes, binary status, and added diff lines.
func ScanStagedForGuard(repoPath string) (GuardScanResult, error) {
	findings := make([]GuardFinding, 0)

	// 1. Check staged file list + binary status via `git diff --cached --numstat`.
	numRes := RunGit(repoPath, "diff", "--cached", "--numstat")
	if numRes.ExitCode != 0 {
		return GuardScanResult{}, FormatGitError("Scanning staged files", numRes)
	}
	stagedStats := ParseNumstat(numRes.Stdout)

	// Also get staged file paths from porcelain v2 (handles unborn HEAD too).
	statusRes := RunGit(repoPath, "status", "--porcelain=v2", "--branch")
	if statusRes.ExitCode != 0 {
		return GuardScanResult{}, FormatGitError("Reading staged status for guard", statusRes)
	}
	status := ParsePorcelainV2(statusRes.Stdout)

	for _, sf := range status.Staged {
		if sf.Status == "D" {
			continue
		}
		if rule, blocked := isBlockedFilename(sf.Path); blocked {
			findings = append(findings, GuardFinding{
				Severity: "blocker",
				Rule:     rule,
				File:     sf.Path,
				Detail:   fmt.Sprintf("Sensitive file %q is staged for commit", sf.Path),
			})
		}

		fullPath := filepath.Join(repoPath, filepath.FromSlash(sf.Path))
		if info, err := os.Stat(fullPath); err == nil && !info.IsDir() {
			size := info.Size()
			if size > largeFileThresholdBytes {
				findings = append(findings, GuardFinding{
					Severity: "warning",
					Rule:     "Large file (> 10 MB)",
					File:     sf.Path,
					Detail:   fmt.Sprintf("Staged file %s is %s", sf.Path, formatByteSize(size)),
				})
			}
			if st, ok := stagedStats[sf.Path]; ok && st.IsBinary {
				findings = append(findings, GuardFinding{
					Severity: "warning",
					Rule:     "Binary file",
					File:     sf.Path,
					Detail:   fmt.Sprintf("Staged binary file %s (%s)", sf.Path, formatByteSize(size)),
				})
			}
		}
	}

	// 2. Scan added lines in `git diff --cached` for secret patterns.
	diffRes := RunGit(repoPath, "diff", "--cached")
	if diffRes.ExitCode != 0 {
		return GuardScanResult{}, FormatGitError("Scanning staged diff for secrets", diffRes)
	}
	diffFiles := ParseUnifiedDiff(diffRes.Stdout)
	for _, df := range diffFiles {
		filePath := df.NewPath
		if filePath == "" {
			filePath = df.OldPath
		}
		for _, hunk := range df.Hunks {
			for _, ln := range hunk.Lines {
				if ln.Type != "add" {
					continue
				}
				findings = append(findings, scanAddedLine(filePath, ln.NewLine, ln.Content)...)
			}
		}
	}

	blockerCount := 0
	warningCount := 0
	for _, f := range findings {
		if f.Severity == "blocker" {
			blockerCount++
		} else {
			warningCount++
		}
	}

	return GuardScanResult{
		Clean:        len(findings) == 0,
		HasBlockers:  blockerCount > 0,
		HasWarnings:  warningCount > 0,
		BlockerCount: blockerCount,
		WarningCount: warningCount,
		Findings:     findings,
		Command:      diffRes.Command,
	}, nil
}

func scanAddedLine(filePath string, lineNum int, content string) []GuardFinding {
	out := make([]GuardFinding, 0)

	if m := rePrivateKey.FindString(content); m != "" {
		out = append(out, GuardFinding{
			Severity: "blocker",
			Rule:     "Private key material",
			File:     filePath,
			Line:     lineNum,
			Excerpt:  maskSecret(m),
			Detail:   "Private key header detected in staged diff",
		})
	}
	if m := reGitHubToken.FindString(content); m != "" {
		out = append(out, GuardFinding{
			Severity: "blocker",
			Rule:     "GitHub token",
			File:     filePath,
			Line:     lineNum,
			Excerpt:  maskSecret(m),
			Detail:   "GitHub token pattern detected in staged diff",
		})
	}
	if m := reAWSAccessKey.FindString(content); m != "" {
		out = append(out, GuardFinding{
			Severity: "blocker",
			Rule:     "AWS access key ID",
			File:     filePath,
			Line:     lineNum,
			Excerpt:  maskSecret(m),
			Detail:   "AWS access key ID pattern detected in staged diff",
		})
	}
	if matches := reGenericSecret.FindStringSubmatch(content); len(matches) >= 3 {
		out = append(out, GuardFinding{
			Severity: "blocker",
			Rule:     "Generic secret assignment",
			File:     filePath,
			Line:     lineNum,
			Excerpt:  maskSecret(matches[2]),
			Detail:   fmt.Sprintf("Potential hardcoded %s assignment", matches[1]),
		})
	}

	return out
}

func isBlockedFilename(relPath string) (string, bool) {
	base := strings.ToLower(filepath.Base(relPath))
	if base == ".env" {
		return "Sensitive filename (.env)", true
	}
	if strings.HasPrefix(base, ".env.") && base != ".env.example" {
		return "Sensitive filename (.env.*)", true
	}
	if strings.HasSuffix(base, ".pem") || strings.HasSuffix(base, ".key") {
		return "Sensitive key/cert file", true
	}
	if strings.HasPrefix(base, "id_rsa") {
		return "SSH private key (id_rsa*)", true
	}
	if strings.HasPrefix(base, "credentials") {
		return "Credentials file (credentials*)", true
	}
	return "", false
}

func maskSecret(s string) string {
	if len(s) <= 4 {
		return s + "…"
	}
	return s[:4] + "…"
}

func formatByteSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}
