package cmdopt

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// BuiltInFilters returns the declarative metadata for OJAS's built-in command filters.
func BuiltInFilters() []FilterInfo {
	never := []string{"errors", "warnings", "failed assertions", "file:line references", "security/permission messages"}
	return []FilterInfo{
		{Name: "git_status", Category: "git", Description: "Groups staged, unstaged, untracked, and conflict entries while keeping branch state.", SupportedArgs: []string{"status", "-s", "--short"}, NeverRemoved: never, FallbackPolicy: "Passthrough on unknown flags or --porcelain", Source: "builtin", Trusted: true},
		{Name: "git_diff", Category: "git", Description: "Removes redundant diff index headers and bounds huge diffs while keeping hunks and conflicts.", SupportedArgs: []string{"diff", "show"}, NeverRemoved: never, FallbackPolicy: "Smart-truncated or passthrough if empty", Source: "builtin", Trusted: true},
		{Name: "git_log", Category: "git", Description: "Compacts multi-line commit blocks into short hash + subject lines.", SupportedArgs: []string{"log"}, NeverRemoved: never, FallbackPolicy: "Passthrough on --format=json or custom formats", Source: "builtin", Trusted: true},
		{Name: "go_test", Category: "go", Description: "Summarizes passing packages/tests and preserves all failing tests, assertions, and file:line refs.", SupportedArgs: []string{"test", "./..."}, NeverRemoved: never, FallbackPolicy: "Passthrough on -json or if larger than raw", Source: "builtin", Trusted: true},
		{Name: "go_build", Category: "go", Description: "Removes download progress and deduplicates repeated compiler diagnostics.", SupportedArgs: []string{"build", "vet"}, NeverRemoved: never, FallbackPolicy: "Passthrough on -json", Source: "builtin", Trusted: true},
		{Name: "npm", Category: "js", Description: "Retains install summaries, peer conflicts, vulnerabilities, and errors while stripping progress bars.", SupportedArgs: []string{"install", "ci", "run", "test"}, NeverRemoved: never, FallbackPolicy: "Passthrough on --json", Source: "builtin", Trusted: true},
		{Name: "tsc", Category: "js", Description: "Deduplicates TypeScript compiler diagnostics while preserving file:line and error codes.", SupportedArgs: []string{"--noEmit"}, NeverRemoved: never, FallbackPolicy: "Smart-truncated or passthrough", Source: "builtin", Trusted: true},
		{Name: "eslint", Category: "js", Description: "Deduplicates lint diagnostics and preserves error/warning locations.", SupportedArgs: []string{"."}, NeverRemoved: never, FallbackPolicy: "Passthrough on --format json", Source: "builtin", Trusted: true},
		{Name: "jest", Category: "js", Description: "Strips passing test lines and retains failed suites and assertion diffs.", SupportedArgs: []string{}, NeverRemoved: never, FallbackPolicy: "Passthrough on --json", Source: "builtin", Trusted: true},
		{Name: "pytest", Category: "python", Description: "Removes PASSED lines and retains failures, tracebacks, and summary.", SupportedArgs: []string{}, NeverRemoved: never, FallbackPolicy: "Smart-truncated or passthrough", Source: "builtin", Trusted: true},
		{Name: "pip", Category: "python", Description: "Strips 'Requirement already satisfied' noise and keeps conflicts/warnings.", SupportedArgs: []string{"install"}, NeverRemoved: never, FallbackPolicy: "Passthrough on --format=json", Source: "builtin", Trusted: true},
		{Name: "rg", Category: "search", Description: "Groups matches by file when output exceeds 25 lines, preserving file paths and line numbers.", SupportedArgs: []string{}, NeverRemoved: never, FallbackPolicy: "Passthrough on --json or <=25 lines", Source: "builtin", Trusted: true},
		{Name: "docker_logs", Category: "docker", Description: "Applies ANSI stripping, timestamp-aware repeat deduplication, and smart truncation.", SupportedArgs: []string{"logs", "compose"}, NeverRemoved: never, FallbackPolicy: "Passthrough if compressed >= raw", Source: "builtin", Trusted: true},
		{Name: "kubectl", Category: "cloud", Description: "Compresses pod/cluster logs and smart-truncates wide tables.", SupportedArgs: []string{"get", "logs", "describe"}, NeverRemoved: never, FallbackPolicy: "Passthrough on -o json / -o yaml", Source: "builtin", Trusted: true},
		{Name: "cargo", Category: "rust", Description: "Summarizes passing cargo tests and preserves compiler errors and failed tests.", SupportedArgs: []string{"test", "build", "clippy"}, NeverRemoved: never, FallbackPolicy: "Passthrough on --message-format=json", Source: "builtin", Trusted: true},
	}
}

// InspectFilter returns metadata for a named built-in filter.
func InspectFilter(name string) (FilterInfo, bool) {
	nl := strings.ToLower(strings.TrimSpace(name))
	for _, f := range BuiltInFilters() {
		if strings.ToLower(f.Name) == nl {
			return f, true
		}
	}
	return FilterInfo{}, false
}

// ParseTOMLFilters parses a subset of TOML filter rules (`[filter.<name>]` or `[filters.<name>]`).
// Project-loaded rules default to Trusted=false until explicitly approved by the user.
func ParseTOMLFilters(tomlText, source string, trusted bool) ([]FilterRule, error) {
	var rules []FilterRule
	var cur *FilterRule

	flush := func() {
		if cur != nil {
			// Security policy: never allow declarative filters to disable error/warning/location preservation.
			cur.PreserveErrors = true
			cur.PreserveWarnings = true
			cur.PreserveFileLines = true
			rules = append(rules, *cur)
			cur = nil
		}
	}

	lines := strings.Split(tomlText, "\n")
	for idx, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			header := strings.TrimSpace(line[1 : len(line)-1])
			var name string
			if strings.HasPrefix(header, "filter.") {
				name = strings.TrimPrefix(header, "filter.")
			} else if strings.HasPrefix(header, "filters.") {
				name = strings.TrimPrefix(header, "filters.")
			} else {
				continue
			}
			flush()
			cur = &FilterRule{
				Name:              strings.Trim(name, `"'`),
				Source:            source,
				Trusted:           trusted,
				PreserveErrors:    true,
				PreserveWarnings:  true,
				PreserveFileLines: true,
			}
			continue
		}
		if cur == nil {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("line %d: invalid key=value", idx+1)
		}
		key := strings.TrimSpace(k)
		val := strings.TrimSpace(v)
		switch key {
		case "description":
			cur.Description = unquoteTOML(val)
		case "match_command":
			cur.MatchCommand = unquoteTOML(val)
		case "exclude_command":
			cur.ExcludeCommand = unquoteTOML(val)
		case "strip_ansi":
			cur.StripANSI = val == "true"
		case "remove_progress":
			cur.RemoveProgress = val == "true"
		case "group_repeated_lines":
			cur.GroupRepeated = val == "true"
		case "remove_success_details":
			if val == "true" {
				cur.StripLines = append(cur.StripLines, `^(?:ok\s+\S+|---\s+PASS:|===\s+RUN\s+|✔\s+)`)
			}
		case "max_lines":
			if n, err := strconv.Atoi(val); err == nil {
				cur.MaxLines = n
			}
		case "head_lines":
			if n, err := strconv.Atoi(val); err == nil {
				cur.HeadLines = n
			}
		case "tail_lines":
			if n, err := strconv.Atoi(val); err == nil {
				cur.TailLines = n
			}
		case "truncate_lines_at":
			if n, err := strconv.Atoi(val); err == nil {
				cur.TruncateLineAt = n
			}
		case "on_empty":
			cur.OnEmpty = unquoteTOML(val)
		case "strip_lines_matching":
			cur.StripLines = append(cur.StripLines, parseTOMLArray(val)...)
		case "keep_lines_matching":
			cur.KeepLines = append(cur.KeepLines, parseTOMLArray(val)...)
		}
	}
	flush()
	return rules, nil
}

func unquoteTOML(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	return s
}

func parseTOMLArray(s string) []string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "[") || !strings.HasSuffix(s, "]") {
		return nil
	}
	inner := strings.TrimSpace(s[1 : len(s)-1])
	if inner == "" {
		return nil
	}
	parts := strings.Split(inner, ",")
	var out []string
	for _, p := range parts {
		if u := unquoteTOML(p); u != "" {
			out = append(out, u)
		}
	}
	return out
}

// LoadProjectFilters loads project-local filters from path, marking them untrusted
// unless approved is true. Untrusted filters are never applied automatically.
func LoadProjectFilters(path string, approved bool) ([]FilterRule, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseTOMLFilters(string(b), "project", approved)
}

// ApplyRule applies a declarative FilterRule while enforcing error/warning preservation.
func ApplyRule(rule FilterRule, raw string) (string, error) {
	if !rule.Trusted {
		return raw, fmt.Errorf("untrusted filter %q requires approval", rule.Name)
	}
	s := raw
	if rule.StripANSI {
		s = StripANSI(s)
	}
	if rule.RemoveProgress {
		s = RemoveProgressLines(s)
	}
	var stripRes []*regexp.Regexp
	for _, p := range rule.StripLines {
		re, err := regexp.Compile(p)
		if err != nil {
			return raw, err
		}
		stripRes = append(stripRes, re)
	}
	var keepRes []*regexp.Regexp
	for _, p := range rule.KeepLines {
		re, err := regexp.Compile(p)
		if err != nil {
			return raw, err
		}
		keepRes = append(keepRes, re)
	}

	lines := strings.Split(s, "\n")
	var out []string
	for _, l := range lines {
		// Safety invariant: never strip actionable error/warning/location lines.
		if actionableRe.MatchString(l) {
			out = append(out, l)
			continue
		}
		stripped := false
		for _, re := range stripRes {
			if re.MatchString(l) {
				stripped = true
				break
			}
		}
		if stripped {
			continue
		}
		if len(keepRes) > 0 {
			matched := false
			for _, re := range keepRes {
				if re.MatchString(l) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		if rule.TruncateLineAt > 0 && len(l) > rule.TruncateLineAt {
			l = l[:rule.TruncateLineAt] + "..."
		}
		out = append(out, l)
	}

	res := strings.Join(out, "\n")
	if rule.GroupRepeated {
		res = DeduplicateLines(res, false)
	}
	if rule.MaxLines > 0 {
		res = SmartTruncate(res, rule.MaxLines)
	}
	if strings.TrimSpace(res) == "" && rule.OnEmpty != "" {
		res = rule.OnEmpty
	}
	return res, nil
}

// TestFilter runs a built-in filter on synthetic sample input for inspection/testing.
func TestFilter(name, sampleInput string) FilterResult {
	parts := strings.Fields(strings.ReplaceAll(name, "_", " "))
	if len(parts) == 0 {
		return FilterResult{Output: sampleInput, FilterName: "none"}
	}
	spec := ParseCommand(parts)
	return ApplyBuiltInFilter(spec, sampleInput, 0, parts[0])
}
