package main

import (
	"bytes"
	"encoding/json"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/engine"
	"os"
	"strings"
	"testing"
)

func TestHookAdapters(t *testing.T) {
	eng, err := engine.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	noise := strings.Repeat("[debug] worker waiting\n", 40) + "FAIL app.go:72\nkeep this note"
	cursor, _ := json.Marshal(map[string]any{"content": []map[string]string{{"type": "text", "text": noise}}})
	for _, tc := range []struct {
		host, key string
		event     map[string]any
	}{
		{"copilot", "modifiedResult", map[string]any{"toolName": "bash", "toolResult": map[string]string{"resultType": "success", "textResultForLlm": noise}}},
		{"antigravity", "overwriteResult", map[string]any{"hookEventName": "PostToolUse", "toolCall": map[string]string{"name": "run_command"}, "result": noise}},
		{"claude", "updatedToolOutput", map[string]any{"hook_event_name": "PostToolUse", "tool_name": "Bash", "tool_response": map[string]any{"stdout": noise, "stderr": "preserved", "interrupted": false}}},
		{"cursor", "updated_mcp_tool_output", map[string]any{"hook_event_name": "postToolUse", "tool_name": "MCP:logs", "tool_output": string(cursor)}},
	} {
		tc.event["model"] = "do-not-echo"
		raw, _ := json.Marshal(tc.event)
		out, _ := json.Marshal(runHook(eng, tc.host, bytes.NewReader(raw)))
		for _, want := range []string{tc.key, "40 times", "FAIL app.go:72", "keep this note"} {
			if !strings.Contains(string(out), want) {
				t.Errorf("%s missing %s: %s", tc.host, want, out)
			}
		}
		if bytes.Contains(out, []byte("do-not-echo")) || (tc.host == "claude" && !bytes.Contains(out, []byte("preserved"))) {
			t.Error(string(out))
		}
	}
	for _, bad := range []string{"invalid", "{}", `{"toolName":"bash","toolResult":{"resultType":"success","textResultForLlm":"unchanged"}}`} {
		if runHook(eng, "copilot", strings.NewReader(bad)) != nil {
			t.Fatal("unexpected rewrite")
		}
	}
	sum, err := eng.Analytics.Summarize()
	if err != nil || sum.TotalRequests != 4 || sum.TotalTokensSaved <= 0 || sum.InputReports != 0 || len(sum.ByModel) != 0 {
		t.Fatal(sum, err)
	}
}

func TestCodexReferences(t *testing.T) {
	eng, err := engine.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	dir, _ := os.Getwd()
	if err = os.Mkdir(".git", 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile("calc.go", []byte("package calc\nfunc ApplyCoupon(){println(123456)}"), 0600); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]string{"hook_event_name": "UserPromptSubmit", "cwd": dir, "prompt": "explain ApplyCoupon private-query"})
	out, _ := json.Marshal(runHook(eng, "codex", bytes.NewReader(raw)))
	if !bytes.Contains(out, []byte("calc.go::ApplyCoupon")) || bytes.Contains(out, []byte("private-query")) || bytes.Contains(out, []byte("123456")) {
		t.Fatal(string(out))
	}
}
