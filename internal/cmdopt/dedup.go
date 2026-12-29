package cmdopt

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/distiller"
)

var (
	ansiRe         = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]|\r`)
	progressLineRe = regexp.MustCompile(`(?i)^(\s*(downloading|fetching|resolving|unpacking|extracting|compiling|building|waiting)\b.*|\s*\d+%\s*\[[#=\-\s>]+\].*|\s*[⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏]\s+.*)$`)
	timestampRe    = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?Z?\s+`)
	actionableRe   = regexp.MustCompile(`(?i)\b(error|err!|fail|failed|fatal|panic|exception|warning|warn|denied|unauthorized|forbidden|permission|conflict|vulnerability|vulnerabilities|expected|actual|assertion|traceback|undefined|cannot find)\b|--- FAIL:`)
)

// StripANSI removes terminal escape sequences and carriage-return progress redraws.
func StripANSI(s string) string {
	if !strings.Contains(s, "\x1b") && !strings.Contains(s, "\r") {
		return s
	}
	// Handle \r overwrites within a line by keeping the final segment after \r.
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if idx := strings.LastIndex(l, "\r"); idx != -1 && idx+1 < len(l) {
			l = l[idx+1:]
		}
		lines[i] = ansiRe.ReplaceAllString(l, "")
	}
	return strings.Join(lines, "\n")
}

// DeduplicateLines collapses consecutive identical lines (or lines differing only by
// leading ISO timestamps when normalizeTimestamps is true), preserving exact counts
// and never collapsing actionable error/warning lines silently.
func DeduplicateLines(s string, normalizeTimestamps bool) string {
	lines := strings.Split(s, "\n")
	if len(lines) < 3 {
		return s
	}
	var out []string
	i := 0
	for i < len(lines) {
		cur := lines[i]
		key := cur
		if normalizeTimestamps {
			key = timestampRe.ReplaceAllString(cur, "")
		}
		j := i + 1
		for j < len(lines) {
			nextKey := lines[j]
			if normalizeTimestamps {
				nextKey = timestampRe.ReplaceAllString(lines[j], "")
			}
			if nextKey != key || strings.TrimSpace(key) == "" {
				break
			}
			j++
		}
		count := j - i
		out = append(out, cur)
		if count >= 3 {
			out = append(out, fmt.Sprintf("  [repeated %d times total]", count))
		} else if count == 2 {
			out = append(out, lines[i+1])
		}
		i = j
	}
	return strings.Join(out, "\n")
}

// RemoveProgressLines strips transient progress indicators while keeping errors/warnings.
func RemoveProgressLines(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if actionableRe.MatchString(l) {
			out = append(out, l)
			continue
		}
		if progressLineRe.MatchString(l) {
			continue
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

// SmartTruncate enforces maxLines while prioritizing actionable error/warning lines,
// file:line references, and head/tail context. Unique error lines are never dropped.
func SmartTruncate(s string, maxLines int) string {
	if maxLines <= 0 {
		return s
	}
	lines := strings.Split(s, "\n")
	if len(lines) <= maxLines {
		return s
	}

	var priorityIdx []int
	seenErr := map[string]bool{}
	for idx, l := range lines {
		if actionableRe.MatchString(l) {
			t := strings.TrimSpace(l)
			if !seenErr[t] {
				seenErr[t] = true
				priorityIdx = append(priorityIdx, idx)
			}
		}
	}

	keep := make(map[int]bool, maxLines+len(priorityIdx))
	for _, idx := range priorityIdx {
		keep[idx] = true
		if idx+1 < len(lines) {
			keep[idx+1] = true
		}
	}

	headBudget := max(2, maxLines/3)
	for i := 0; i < len(lines) && i < headBudget && len(keep) < maxLines; i++ {
		keep[i] = true
	}
	tailBudget := max(2, maxLines/3)
	for i := len(lines) - 1; i >= 0 && len(lines)-i <= tailBudget && len(keep) < maxLines; i-- {
		keep[i] = true
	}

	var out []string
	omitted := 0
	for idx, l := range lines {
		if keep[idx] {
			if omitted > 0 {
				out = append(out, fmt.Sprintf("... [%d lines omitted] ...", omitted))
				omitted = 0
			}
			out = append(out, l)
		} else {
			omitted++
		}
	}
	if omitted > 0 {
		out = append(out, fmt.Sprintf("... [%d lines omitted] ...", omitted))
	}
	return strings.Join(out, "\n")
}

// CompressLogOutput applies ANSI stripping, progress removal, repeat deduplication,
// and falls back to distiller.Distill when high noise is detected.
func CompressLogOutput(raw string, maxLines int) string {
	if raw == "" {
		return raw
	}
	cleaned := StripANSI(raw)
	cleaned = RemoveProgressLines(cleaned)
	cleaned = DeduplicateLines(cleaned, true)
	cleaned = distiller.CompactRepeats(cleaned)
	if maxLines > 0 {
		cleaned = SmartTruncate(cleaned, maxLines)
	}
	if len(cleaned) >= len(raw) {
		return raw
	}
	return cleaned
}
