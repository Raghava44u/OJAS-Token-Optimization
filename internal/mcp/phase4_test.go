package mcp

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/cmdopt"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/engine"
)

func TestPhase4MCPTools(t *testing.T) {
	dir := t.TempDir()
	eng, err := engine.New(filepath.Join(dir, "ojas_home"))
	if err != nil {
		t.Fatal(err)
	}
	srv := &Server{Engine: eng}

	// 1. tools/list includes both legacy and Phase 4 tools
	listResp := srv.HandleRequest(rpcRequest{JSONRPC: "2.0", ID: json.RawMessage("1"), Method: "tools/list"})
	listBytes, _ := json.Marshal(listResp)
	for _, name := range []string{
		"ojas_index_repo", "ojas_select_context", "ojas_distill_log",
		"ojas_retrieve_symbol", "ojas_retrieve_log", "ojas_get_analytics",
		"ojas_optimize_command_output", "ojas_list_filters", "ojas_recover_output",
	} {
		if !strings.Contains(string(listBytes), name) {
			t.Fatalf("missing MCP tool %s", name)
		}
	}

	// 2. ojas_optimize_command_output
	params, _ := json.Marshal(map[string]any{
		"name": "ojas_optimize_command_output",
		"arguments": map[string]any{
			"command":   "go test ./...",
			"stdout":    "=== RUN   TestA\n--- PASS: TestA (0.00s)\nok  \tpkg/a\t0.01s\n--- FAIL: TestB (0.01s)\n    b_test.go:12: failed\n",
			"exit_code": 1,
		},
	})
	resp := srv.handleToolCall(json.RawMessage("2"), params)
	b, _ := json.Marshal(resp)
	if !strings.Contains(string(b), "TestB") || !strings.Contains(string(b), "go_test") {
		t.Fatalf("unexpected optimize_command_output response: %s", string(b))
	}

	// 3. ojas_recover_output
	store := cmdopt.NewRecoveryStore(filepath.Join(eng.HomeDir, "recovery"))
	id, err := store.Save(dir, "go test ./...", 1, "line1\nERROR: boom\nline3")
	if err != nil {
		t.Fatal(err)
	}
	recParams, _ := json.Marshal(map[string]any{
		"name": "ojas_recover_output",
		"arguments": map[string]any{
			"output_id":   id,
			"repo_path":   dir,
			"errors_only": true,
		},
	})
	recResp := srv.handleToolCall(json.RawMessage("3"), recParams)
	rb, _ := json.Marshal(recResp)
	if !strings.Contains(string(rb), "ERROR: boom") {
		t.Fatalf("unexpected recover response: %s", string(rb))
	}
}
