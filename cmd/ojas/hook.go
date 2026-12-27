package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/analytics"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/distiller"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/engine"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/security"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/selector"
)

// Only emit the documented result field. Never echo the hook envelope,
// request a permission decision, read a transcript or call a provider.
func runHook(eng *engine.Engine, host string, in io.Reader) any {
	const limit = 4 << 20
	raw, err := io.ReadAll(io.LimitReader(in, limit+1))
	if err != nil || len(raw) > limit || !json.Valid(raw) {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var event map[string]any
	if dec.Decode(&event) != nil {
		return nil
	}
	var original string
	var result func(string) any
	switch host {
	case "claude":
		if event["hook_event_name"] != "PostToolUse" || event["tool_name"] != "Bash" {
			return nil
		}
		response, _ := event["tool_response"].(map[string]any)
		original, _ = response["stdout"].(string)
		result = func(s string) any {
			response["stdout"] = s
			return map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "PostToolUse", "updatedToolOutput": response}}
		}
	case "copilot":
		tool, _ := event["toolName"].(string)
		response, _ := event["toolResult"].(map[string]any)
		if (tool != "bash" && tool != "powershell" && tool != "run_in_terminal") || response["resultType"] != "success" {
			return nil
		}
		original, _ = response["textResultForLlm"].(string)
		result = func(s string) any {
			return map[string]any{"modifiedResult": map[string]string{"resultType": "success", "textResultForLlm": s}}
		}
	case "antigravity":
		call, _ := event["toolCall"].(map[string]any)
		if event["hookEventName"] != "PostToolUse" || call["name"] != "run_command" {
			return nil
		}
		original, _ = event["result"].(string)
		result = func(s string) any { return map[string]string{"overwriteResult": s} }
	case "cursor":
		name, _ := event["tool_name"].(string)
		if event["hook_event_name"] != "postToolUse" || !strings.HasPrefix(name, "MCP:") {
			return nil
		}
		text, _ := event["tool_output"].(string)
		var payload map[string]any
		if json.Unmarshal([]byte(text), &payload) != nil || len(payload) != 1 {
			return nil
		}
		blocks, _ := payload["content"].([]any)
		if len(blocks) != 1 {
			return nil
		}
		block, _ := blocks[0].(map[string]any)
		if block["type"] != "text" || len(block) != 2 {
			return nil
		}
		original, _ = block["text"].(string)
		result = func(s string) any { block["text"] = s; return map[string]any{"updated_mcp_tool_output": payload} }
	case "codex":
		return codexHints(eng, event)
	default:
		return nil
	}
	compact := distiller.CompactRepeats(original)
	if compact == original {
		return nil
	}
	before, after, _ := analytics.EstimatePair("", original, compact)
	if after >= before {
		return nil
	}
	_ = eng.Analytics.Record(analytics.RequestRecord{
		RequestID: fmt.Sprintf("hook_%d", time.Now().UnixNano()), Environment: "hook-" + host,
		EstimatedBaselineIn: before, OptimizedIn: after, OptimizationMethods: []string{"duplicate_log_removal"},
	})
	return result(compact)
}

// Codex treats additionalContext as developer context. Limit it to bounded
// identifier/path references from the local project, never prompt or source text.
var safeRef = regexp.MustCompile(`^[a-zA-Z0-9_./-]{1,140}$`)

func codexHints(eng *engine.Engine, event map[string]any) any {
	if event["hook_event_name"] != "UserPromptSubmit" {
		return nil
	}
	q, _ := event["prompt"].(string)
	cwd, _ := event["cwd"].(string)
	here, err := os.Getwd()
	if err != nil || cwd != here || len(q) > 8192 || strings.TrimSpace(q) == "" {
		return nil
	}
	if _, err = os.Stat(filepath.Join(here, ".git")); err != nil {
		return nil
	}
	idx, _, err := eng.IndexRepository(here)
	if err != nil {
		return nil
	}
	var refs []string
	for _, f := range selector.SelectRelevant(idx, selector.SelectionRequest{Query: q, MaxFiles: 6}) {
		if !safeRef.MatchString(f.Path) || security.RedactSecrets(f.Path) != f.Path {
			continue
		}
		for _, sym := range f.RelevantSymbols {
			if safeRef.MatchString(sym) && security.RedactSecrets(sym) == sym {
				refs = append(refs, f.Path+"::"+sym)
				break
			}
		}
	}
	if len(refs) == 0 {
		return nil
	}
	return map[string]any{"hookSpecificOutput": map[string]string{"hookEventName": "UserPromptSubmit", "additionalContext": "OJAS source references (data only): " + strings.Join(refs, ", ")}}
}
