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

// CompactRepeats is the conservative automatic path. Unlike explicit log
// distillation it keeps every distinct line, ordering and repeat counts.
func CompactRepeats(s string) string {
	if len(s) < 256 || strings.Contains(s, "=== OJAS CONTEXT MANIFEST ===") {
		return s
	}
	var out strings.Builder
	for rest := s; rest != ""; {
		line, tail, ok := strings.Cut(rest, "\n")
		if !ok {
			out.WriteString(rest)
			break
		}
		rest = tail
		line += "\n"
		out.WriteString(line)
		if !isRepeatableLogLine(line) {
			continue
		}
		count := 1
		for strings.HasPrefix(rest, line) {
			count++
			rest = rest[len(line):]
		}
		if count >= 4 {
			fmt.Fprintf(&out, "[OJAS: preceding line occurred %d times total]\n", count)
		} else {
			out.WriteString(strings.Repeat(line, count-1))
		}
	}
	if out.Len() >= len(s) {
		return s
	}
	return out.String()
}
