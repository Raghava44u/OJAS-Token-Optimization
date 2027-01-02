package distiller

import (
	"fmt"
	"strings"
)

var repeatableLogPrefixes = []string{
	"[debug] ", "[trace] ", "[telemetry] ",
	"[info] ", "[warn] ", "[warning] ", "[log] ",
	"DEBUG ", "TRACE ", "INFO ", "WARN ", "WARNING ",
}

func isRepeatableLogLine(line string) bool {
	for _, p := range repeatableLogPrefixes {
		if strings.HasPrefix(line, p) {
			return true
		}
	}
	return false
}

// CollapseConsecutiveLines collapses consecutive identical lines (or lines that
// match after applying keyFn) when a run reaches minRun lines, preserving exact
// line ordering and counts. Shared by distiller hooks and cmdopt filters.
func CollapseConsecutiveLines(s string, minRun int, keyFn func(string) string, allowFn func(string) bool, labelFmt string) string {
	lines := strings.Split(s, "\n")
	if len(lines) < minRun {
		return s
	}
	var out []string
	i := 0
	for i < len(lines) {
		cur := lines[i]
		if allowFn != nil && !allowFn(cur) {
			out = append(out, cur)
			i++
			continue
		}
		key := cur
		if keyFn != nil {
			key = keyFn(cur)
		}
		if strings.TrimSpace(key) == "" {
			out = append(out, cur)
			i++
			continue
		}
		j := i + 1
		for j < len(lines) {
			nextKey := lines[j]
			if keyFn != nil {
				nextKey = keyFn(lines[j])
			}
			if nextKey != key {
				break
			}
			j++
		}
		count := j - i
		out = append(out, cur)
		if count >= minRun {
			out = append(out, fmt.Sprintf(labelFmt, count))
		} else {
			out = append(out, lines[i+1:j]...)
		}
		i = j
	}
	return strings.Join(out, "\n")
}

// CompactRepeats is the conservative automatic path. Unlike explicit log
// distillation it keeps every distinct line, ordering and repeat counts.
func CompactRepeats(s string) string {
	if len(s) < 256 || strings.Contains(s, "=== OJAS CONTEXT MANIFEST ===") {
		return s
	}
	compacted := CollapseConsecutiveLines(s, 4, nil, isRepeatableLogLine, "[OJAS: preceding line occurred %d times total]")
	if len(compacted) >= len(s) {
		return s
	}
	return compacted
}
