package distiller

import (
	"regexp"
	"strings"
)

var (
	ansiRegex     = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]|\\u001b\[[0-9;]*[a-zA-Z]`)
	fileLineRegex = regexp.MustCompile(`([A-Za-z0-9_.\-/\\]+\.(?:go|ts|tsx|js|jsx|py|java|rs|c|cpp)):(\d+)`)
)

// Result holds the distilled log output and metrics for diagnostics.
type Result struct {
	Distilled     string   `json:"distilled"`
	RawLines      int      `json:"raw_lines"`
	KeptLines     int      `json:"kept_lines"`
	RemovedLines  int      `json:"removed_lines"`
	FileRefs      []string `json:"file_refs"`
	OriginalChars int      `json:"original_chars"`
	DistilledChars int     `json:"distilled_chars"`
}

var noisePrefixes = []string{
	"[pretest]", "[loader]", "[runner]", "[telemetry]", "[diagnostic]",
	"[debug]", "[trace]", "- node:", "- file://", "npm warn", "npm notice",
	"npm err! path", "npm err! command", "npm err! a complete log",
}

var keepKeywords = []string{
	"error", "fail", "exception", "panic", "fatal", "assertionerror",
	"expected", "actual", "!==", "===", "undefined", "cannot find",
	"syntaxerror", "typeerror", "referenceerror", "traceback", "warning:",
	"✖", "FAIL ", "--- FAIL:", "test at ",
}

// Distill cleans ANSI codes, telemetry, debug spam, and deep runtime stack frames
// while preserving meaningful errors, warnings, assertions, and app file:line refs.
func Distill(raw string) Result {
	cleaned := ansiRegex.ReplaceAllString(raw, "")
	lines := strings.Split(cleaned, "\n")

	kept := make([]string, 0, len(lines)/4+1)
	seen := make(map[string]bool)
	fileRefSet := make(map[string]bool)
	var fileRefs []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		lower := strings.ToLower(trimmed)

		// Skip runtime/internal stack frames
		if strings.Contains(lower, "node:internal/") ||
			strings.Contains(lower, "node_modules/") ||
			strings.Contains(lower, "/usr/local/go/src/runtime/") {
			continue
		}

		// Skip noisy runner/telemetry prefixes
		isNoise := false
		for _, p := range noisePrefixes {
			if strings.HasPrefix(lower, p) {
				isNoise = true
				break
			}
		}
		if isNoise {
			continue
		}

		// Skip passing test chatter
		if strings.HasPrefix(trimmed, "✔ ") || strings.HasPrefix(trimmed, "ℹ ") || strings.HasPrefix(trimmed, "--- PASS:") {
			continue
		}

		// Extract app file:line references
		for _, m := range fileLineRegex.FindAllString(trimmed, -1) {
			if !fileRefSet[m] {
				fileRefSet[m] = true
				fileRefs = append(fileRefs, m)
			}
		}

		// Keep lines with error/warning/assertion signal or file:line references
		shouldKeep := fileLineRegex.MatchString(trimmed)
		if !shouldKeep {
			for _, kw := range keepKeywords {
				if strings.Contains(lower, kw) {
					shouldKeep = true
					break
				}
			}
		}
		if !shouldKeep && (strings.HasPrefix(trimmed, "at ") && !strings.Contains(lower, "internal/")) {
			shouldKeep = true
		}

		if shouldKeep {
			if !seen[trimmed] {
				seen[trimmed] = true
				kept = append(kept, strings.TrimRight(line, " \t\r"))
			}
		}
	}

	distilled := strings.Join(kept, "\n")
	if distilled == "" && len(lines) > 0 {
		// Never return completely empty output if raw had content; keep last 5 non-empty lines
		var tail []string
		for i := len(lines) - 1; i >= 0 && len(tail) < 5; i-- {
			if t := strings.TrimSpace(lines[i]); t != "" {
				tail = append([]string{t}, tail...)
			}
		}
		distilled = strings.Join(tail, "\n")
		kept = tail
	}

	return Result{
		Distilled:      distilled,
		RawLines:       len(lines),
		KeptLines:      len(kept),
		RemovedLines:   len(lines) - len(kept),
		FileRefs:       fileRefs,
		OriginalChars:  len(raw),
		DistilledChars: len(distilled),
	}
}
