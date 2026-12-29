package cmdopt

import (
	"encoding/json"
	"strings"
)

// DetectOutputKind classifies command output without mutating it.
func DetectOutputKind(spec CommandSpec, raw string) OutputKind {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return OutputPlainText
	}
	if (strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}")) ||
		(strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]")) {
		if json.Valid([]byte(trimmed)) {
			return OutputJSON
		}
	}

	lines := strings.Split(trimmed, "\n")
	if len(lines) >= 2 {
		jsonLines := 0
		checked := 0
		for _, l := range lines {
			lt := strings.TrimSpace(l)
			if lt == "" {
				continue
			}
			checked++
			if strings.HasPrefix(lt, "{") && json.Valid([]byte(lt)) {
				jsonLines++
			}
			if checked >= 10 {
				break
			}
		}
		if checked > 0 && jsonLines == checked {
			return OutputJSONLines
		}
	}

	if spec.BaseName == "git" {
		return OutputGit
	}
	if spec.BaseName == "go" && spec.Subcommand == "test" ||
		spec.BaseName == "pytest" || spec.BaseName == "jest" || spec.BaseName == "vitest" {
		return OutputTestReport
	}
	if spec.BaseName == "tsc" || spec.BaseName == "mypy" || spec.BaseName == "ruff" || spec.BaseName == "eslint" {
		return OutputCompilerDiag
	}
	if spec.BaseName == "docker" && (spec.Subcommand == "ps" || spec.Subcommand == "images") ||
		spec.BaseName == "kubectl" && spec.Subcommand == "get" {
		return OutputTabular
	}
	return OutputPlainText
}

// OptimizeStructured handles JSON and JSONL safely: it never replaces machine-readable
// JSON with a prose summary, and only compacts whitespace if valid and smaller.
func OptimizeStructured(kind OutputKind, raw string) (string, bool) {
	switch kind {
	case OutputJSON:
		var v any
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			return raw, false
		}
		compact, err := json.Marshal(v)
		if err != nil {
			return raw, false
		}
		out := string(compact)
		if len(out) >= len(raw) {
			return raw, false
		}
		return out, true
	case OutputJSONLines:
		lines := strings.Split(raw, "\n")
		var out []string
		for _, l := range lines {
			lt := strings.TrimSpace(l)
			if lt == "" {
				continue
			}
			var obj map[string]any
			if err := json.Unmarshal([]byte(lt), &obj); err != nil {
				return raw, false
			}
			b, err := json.Marshal(obj)
			if err != nil {
				return raw, false
			}
			out = append(out, string(b))
		}
		joined := strings.Join(out, "\n")
		if len(joined) >= len(raw) {
			return raw, false
		}
		return joined, true
	default:
		return raw, false
	}
}
