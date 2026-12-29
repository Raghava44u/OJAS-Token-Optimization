package cmdopt

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

var (
	goPassLineRe  = regexp.MustCompile(`^(?:ok\s+\S+.*|\?\s+\S+\s+\[no test files\]|=== RUN\s+.*|--- PASS:\s+.*|\s*PASS\s*)$`)
	gitHunkHeader = regexp.MustCompile(`^@@ .* @@.*$`)
)

func filterGit(spec CommandSpec, raw string, exitCode int) FilterResult {
	s := StripANSI(raw)
	switch spec.Subcommand {
	case "status":
		return FilterResult{Output: filterGitStatus(s), FilterName: "git_status", OutputKind: OutputGit, Applied: true}
	case "diff", "show":
		return FilterResult{Output: filterGitDiff(s), FilterName: "git_" + spec.Subcommand, OutputKind: OutputGit, Applied: true}
	case "log":
		return FilterResult{Output: filterGitLog(s), FilterName: "git_log", OutputKind: OutputGit, Applied: true}
	case "branch":
		return FilterResult{Output: filterGitBranch(s), FilterName: "git_branch", OutputKind: OutputGit, Applied: true}
	default:
		if exitCode != 0 {
			return FilterResult{Output: s, FilterName: "git_passthrough", OutputKind: OutputGit, Applied: false}
		}
		return FilterResult{Output: DeduplicateLines(s, false), FilterName: "git_generic", OutputKind: OutputGit, Applied: true}
	}
}

func filterGitStatus(raw string) string {
	lines := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	var branch string
	var staged, unstaged, untracked, conflicts, other []string
	section := ""
	for _, l := range lines {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "## "):
			branch = strings.TrimPrefix(t, "## ")
		case strings.HasPrefix(t, "On branch "):
			branch = strings.TrimPrefix(t, "On branch ")
		case strings.HasPrefix(t, "HEAD detached"):
			branch = t
		case strings.HasPrefix(t, "Changes to be committed:"):
			section = "staged"
		case strings.HasPrefix(t, "Changes not staged for commit:"):
			section = "unstaged"
		case strings.HasPrefix(t, "Untracked files:"):
			section = "untracked"
		case strings.HasPrefix(t, "Unmerged paths:"):
			section = "conflict"
		case strings.HasPrefix(t, "(use \"git ") || t == "":
			continue
		case strings.HasPrefix(l, "UU ") || strings.HasPrefix(l, "AA ") || strings.HasPrefix(l, "DD "):
			conflicts = append(conflicts, t)
		case len(l) >= 3 && (l[0] == 'M' || l[0] == 'A' || l[0] == 'D' || l[0] == 'R') && l[1] == ' ':
			staged = append(staged, t)
		case len(l) >= 3 && l[0] == ' ' && (l[1] == 'M' || l[1] == 'D'):
			unstaged = append(unstaged, t)
		case strings.HasPrefix(l, "?? "):
			untracked = append(untracked, strings.TrimPrefix(l, "?? "))
		case section == "staged":
			staged = append(staged, t)
		case section == "unstaged":
			unstaged = append(unstaged, t)
		case section == "untracked":
			untracked = append(untracked, t)
		case section == "conflict":
			conflicts = append(conflicts, t)
		default:
			other = append(other, t)
		}
	}
	var out []string
	if branch != "" {
		out = append(out, "branch: "+branch)
	}
	if len(conflicts) > 0 {
		out = append(out, fmt.Sprintf("conflicts (%d):\n  %s", len(conflicts), strings.Join(conflicts, "\n  ")))
	}
	if len(staged) > 0 {
		out = append(out, fmt.Sprintf("staged (%d):\n  %s", len(staged), strings.Join(staged, "\n  ")))
	}
	if len(unstaged) > 0 {
		out = append(out, fmt.Sprintf("unstaged (%d):\n  %s", len(unstaged), strings.Join(unstaged, "\n  ")))
	}
	if len(untracked) > 0 {
		out = append(out, fmt.Sprintf("untracked (%d):\n  %s", len(untracked), strings.Join(untracked, "\n  ")))
	}
	if len(out) == 0 {
		return strings.Join(other, "\n")
	}
	if len(other) > 0 {
		out = append(out, strings.Join(other, "\n"))
	}
	return strings.Join(out, "\n")
}

func filterGitDiff(raw string) string {
	lines := strings.Split(raw, "\n")
	var out []string
	for _, l := range lines {
		switch {
		case strings.HasPrefix(l, "diff --git "):
			out = append(out, l)
		case strings.HasPrefix(l, "commit ") || strings.HasPrefix(l, "Author:") || strings.HasPrefix(l, "Date:"):
			out = append(out, l)
		case strings.HasPrefix(l, "index ") || strings.HasPrefix(l, "--- ") || strings.HasPrefix(l, "+++ "):
			continue
		case gitHunkHeader.MatchString(l):
			out = append(out, l)
		case strings.HasPrefix(l, "+") || strings.HasPrefix(l, "-"):
			out = append(out, l)
		case strings.HasPrefix(l, "Binary files ") || strings.HasPrefix(l, "CONFLICT"):
			out = append(out, l)
		case strings.HasPrefix(l, "    ") && len(out) > 0 && strings.HasPrefix(out[len(out)-1], "Date:"):
			out = append(out, l)
		}
	}
	res := strings.Join(out, "\n")
	if strings.TrimSpace(res) == "" {
		return raw
	}
	return SmartTruncate(res, 160)
}

func filterGitLog(raw string) string {
	lines := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	var out []string
	var curHash, curMsg string
	flush := func() {
		if curHash != "" {
			short := curHash
			if len(short) > 10 {
				short = short[:10]
			}
			if curMsg != "" {
				out = append(out, short+" "+curMsg)
			} else {
				out = append(out, short)
			}
			curHash, curMsg = "", ""
		}
	}
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(l, "commit ") {
			flush()
			curHash = strings.TrimSpace(strings.TrimPrefix(l, "commit "))
			if idx := strings.IndexByte(curHash, ' '); idx != -1 {
				curHash = curHash[:idx]
			}
			continue
		}
		if strings.HasPrefix(l, "Author:") || strings.HasPrefix(l, "Date:") || strings.HasPrefix(l, "Merge:") || t == "" {
			continue
		}
		if curHash != "" && curMsg == "" {
			curMsg = t
			continue
		}
		if curHash == "" && t != "" {
			out = append(out, t)
		}
	}
	flush()
	if len(out) == 0 {
		return raw
	}
	return SmartTruncate(strings.Join(out, "\n"), 60)
}

func filterGitBranch(raw string) string {
	lines := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	var out []string
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t != "" {
			out = append(out, t)
		}
	}
	return SmartTruncate(strings.Join(out, "\n"), 60)
}

func filterGo(spec CommandSpec, raw string, exitCode int) FilterResult {
	s := StripANSI(raw)
	switch spec.Subcommand {
	case "test":
		return FilterResult{Output: filterGoTest(s, exitCode), FilterName: "go_test", OutputKind: OutputTestReport, Applied: true}
	case "build", "vet":
		return FilterResult{Output: filterCompilerOrBuild(s, "go "+spec.Subcommand, exitCode), FilterName: "go_" + spec.Subcommand, OutputKind: OutputCompilerDiag, Applied: true}
	case "list":
		return FilterResult{Output: SmartTruncate(DeduplicateLines(s, false), 80), FilterName: "go_list", OutputKind: OutputPlainText, Applied: true}
	default:
		return FilterResult{Output: CompressLogOutput(s, 80), FilterName: "go_generic", OutputKind: OutputPlainText, Applied: true}
	}
}

func filterGoTest(raw string, exitCode int) string {
	lines := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	passedPkgs := 0
	noTestPkgs := 0
	passedTests := 0
	var failed []string
	var warnings []string

	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		switch {
		case strings.HasPrefix(t, "ok ") || strings.HasPrefix(t, "ok\t"):
			passedPkgs++
		case strings.Contains(t, "[no test files]"):
			noTestPkgs++
		case strings.HasPrefix(t, "--- PASS:"):
			passedTests++
		case strings.HasPrefix(t, "=== RUN"):
			continue
		case goPassLineRe.MatchString(t):
			continue
		case strings.HasPrefix(strings.ToLower(t), "go: downloading "):
			continue
		case strings.Contains(strings.ToLower(t), "warning:"):
			warnings = append(warnings, l)
		default:
			failed = append(failed, l)
		}
	}

	if exitCode == 0 && len(failed) == 0 && len(warnings) == 0 {
		return fmt.Sprintf("go test: ok (%d packages passed, %d tests passed, %d no-test packages)", passedPkgs, passedTests, noTestPkgs)
	}
	var out []string
	out = append(out, fmt.Sprintf("go test: exit=%d (%d packages ok, %d tests ok)", exitCode, passedPkgs, passedTests))
	out = append(out, warnings...)
	out = append(out, DeduplicateLines(strings.Join(failed, "\n"), false))
	return SmartTruncate(strings.Join(out, "\n"), 120)
}

func filterCompilerOrBuild(raw, label string, exitCode int) string {
	s := RemoveProgressLines(StripANSI(raw))
	s = DeduplicateLines(s, false)
	if strings.TrimSpace(s) == "" && exitCode == 0 {
		return label + ": ok"
	}
	return SmartTruncate(s, 120)
}

func filterJS(spec CommandSpec, raw string, exitCode int) FilterResult {
	s := RemoveProgressLines(StripANSI(raw))
	switch spec.BaseName {
	case "npm", "pnpm", "yarn":
		lines := strings.Split(s, "\n")
		var kept []string
		for _, l := range lines {
			tl := strings.ToLower(strings.TrimSpace(l))
			if tl == "" {
				continue
			}
			if actionableRe.MatchString(l) ||
				strings.HasPrefix(tl, "added ") ||
				strings.HasPrefix(tl, "removed ") ||
				strings.HasPrefix(tl, "up to date") ||
				strings.Contains(tl, "packages in ") ||
				strings.Contains(tl, "vulnerabilit") ||
				strings.Contains(tl, "eresolve") ||
				strings.Contains(tl, "peer dep") {
				kept = append(kept, l)
			}
		}
		if len(kept) == 0 {
			kept = strings.Split(SmartTruncate(s, 30), "\n")
		}
		return FilterResult{Output: SmartTruncate(DeduplicateLines(strings.Join(kept, "\n"), false), 80), FilterName: spec.BaseName, OutputKind: OutputPlainText, Applied: true}
	case "tsc", "eslint":
		return FilterResult{Output: filterCompilerOrBuild(s, spec.BaseName, exitCode), FilterName: spec.BaseName, OutputKind: OutputCompilerDiag, Applied: true}
	case "jest", "vitest":
		lines := strings.Split(s, "\n")
		var kept []string
		for _, l := range lines {
			t := strings.TrimSpace(l)
			if t == "" {
				continue
			}
			if strings.HasPrefix(t, "PASS ") || strings.HasPrefix(t, "✓ ") || strings.HasPrefix(t, "✔ ") {
				continue
			}
			kept = append(kept, l)
		}
		if len(kept) == 0 && exitCode == 0 {
			return FilterResult{Output: spec.BaseName + ": all tests passed", FilterName: spec.BaseName, OutputKind: OutputTestReport, Applied: true}
		}
		return FilterResult{Output: SmartTruncate(DeduplicateLines(strings.Join(kept, "\n"), false), 120), FilterName: spec.BaseName, OutputKind: OutputTestReport, Applied: true}
	}
	return FilterResult{Output: s, FilterName: spec.BaseName, OutputKind: OutputPlainText, Applied: false}
}

func filterPython(spec CommandSpec, raw string, exitCode int) FilterResult {
	s := RemoveProgressLines(StripANSI(raw))
	switch spec.BaseName {
	case "pytest":
		lines := strings.Split(s, "\n")
		var kept []string
		for _, l := range lines {
			t := strings.TrimSpace(l)
			if t == "" {
				continue
			}
			if strings.HasSuffix(t, " PASSED") && !actionableRe.MatchString(l) {
				continue
			}
			kept = append(kept, l)
		}
		return FilterResult{Output: SmartTruncate(DeduplicateLines(strings.Join(kept, "\n"), false), 120), FilterName: "pytest", OutputKind: OutputTestReport, Applied: true}
	case "pip":
		lines := strings.Split(s, "\n")
		var kept []string
		for _, l := range lines {
			tl := strings.ToLower(strings.TrimSpace(l))
			if strings.HasPrefix(tl, "requirement already satisfied:") {
				continue
			}
			if tl != "" {
				kept = append(kept, l)
			}
		}
		return FilterResult{Output: SmartTruncate(DeduplicateLines(strings.Join(kept, "\n"), false), 60), FilterName: "pip", OutputKind: OutputPlainText, Applied: true}
	case "ruff", "mypy":
		return FilterResult{Output: filterCompilerOrBuild(s, spec.BaseName, exitCode), FilterName: spec.BaseName, OutputKind: OutputCompilerDiag, Applied: true}
	}
	return FilterResult{Output: s, FilterName: spec.BaseName, OutputKind: OutputPlainText, Applied: false}
}

func filterSearchAndFiles(spec CommandSpec, raw string, _ int) FilterResult {
	s := StripANSI(raw)
	switch spec.BaseName {
	case "rg", "grep":
		lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
		if len(lines) <= 25 {
			return FilterResult{Output: s, FilterName: spec.BaseName, OutputKind: OutputPlainText, Applied: false}
		}
		grouped := map[string][]string{}
		var order []string
		var other []string
		for _, l := range lines {
			if idx := strings.IndexByte(l, ':'); idx > 0 {
				file := l[:idx]
				rest := l[idx+1:]
				if _, ok := grouped[file]; !ok {
					order = append(order, file)
				}
				grouped[file] = append(grouped[file], rest)
			} else if strings.TrimSpace(l) != "" {
				other = append(other, l)
			}
		}
		if len(order) == 0 {
			return FilterResult{Output: SmartTruncate(s, 80), FilterName: spec.BaseName, OutputKind: OutputPlainText, Applied: true}
		}
		var out []string
		for _, f := range order {
			matches := grouped[f]
			out = append(out, fmt.Sprintf("%s (%d matches):", f, len(matches)))
			for i, m := range matches {
				if i >= 10 {
					out = append(out, fmt.Sprintf("  ... (%d more matches in %s)", len(matches)-10, f))
					break
				}
				out = append(out, "  "+m)
			}
		}
		out = append(out, other...)
		return FilterResult{Output: SmartTruncate(strings.Join(out, "\n"), 120), FilterName: spec.BaseName, OutputKind: OutputPlainText, Applied: true}
	case "find":
		lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
		if len(lines) <= 40 {
			return FilterResult{Output: s, FilterName: "find", OutputKind: OutputPlainText, Applied: false}
		}
		byDir := map[string][]string{}
		for _, l := range lines {
			t := strings.TrimSpace(l)
			if t == "" {
				continue
			}
			dir := path.Dir(t)
			byDir[dir] = append(byDir[dir], path.Base(t))
		}
		dirs := make([]string, 0, len(byDir))
		for d := range byDir {
			dirs = append(dirs, d)
		}
		sort.Strings(dirs)
		var out []string
		for _, d := range dirs {
			out = append(out, fmt.Sprintf("%s/ (%d): %s", d, len(byDir[d]), strings.Join(byDir[d][:min(8, len(byDir[d]))], ", ")))
		}
		return FilterResult{Output: SmartTruncate(strings.Join(out, "\n"), 100), FilterName: "find", OutputKind: OutputPlainText, Applied: true}
	case "ls", "tree":
		return FilterResult{Output: SmartTruncate(s, 100), FilterName: spec.BaseName, OutputKind: OutputPlainText, Applied: true}
	}
	return FilterResult{Output: s, FilterName: spec.BaseName, OutputKind: OutputPlainText, Applied: false}
}

func filterDocker(spec CommandSpec, raw string, _ int) FilterResult {
	s := StripANSI(raw)
	switch spec.Subcommand {
	case "ps", "images":
		return FilterResult{Output: SmartTruncate(s, 80), FilterName: "docker_" + spec.Subcommand, OutputKind: OutputTabular, Applied: true}
	case "logs", "compose":
		return FilterResult{Output: CompressLogOutput(s, 120), FilterName: "docker_" + spec.Subcommand, OutputKind: OutputStructuredLog, Applied: true}
	default:
		return FilterResult{Output: CompressLogOutput(s, 100), FilterName: "docker_generic", OutputKind: OutputPlainText, Applied: true}
	}
}
