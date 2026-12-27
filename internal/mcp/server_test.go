package mcp

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/engine"
)

func TestMCPInitializeAndToolsList(t *testing.T) {
	eng, _ := engine.New(t.TempDir())
	srv := &Server{Engine: eng}

	initParams, _ := json.Marshal(map[string]any{"protocolVersion": "2025-03-26"})
	resp := srv.HandleRequest(rpcRequest{JSONRPC: "2.0", ID: json.RawMessage(`1`), Method: "initialize", Params: initParams})
	if resp.Error != nil {
		t.Fatalf("initialize error: %+v", resp.Error)
	}
	resMap := resp.Result.(map[string]any)
	if resMap["protocolVersion"] != "2025-03-26" {
		t.Fatalf("expected negotiated protocolVersion 2025-03-26, got %v", resMap["protocolVersion"])
	}

	pingResp := srv.HandleRequest(rpcRequest{JSONRPC: "2.0", ID: json.RawMessage(`4`), Method: "ping"})
	if pingResp.Error != nil {
		t.Fatalf("ping error: %+v", pingResp.Error)
	}

	listResp := srv.HandleRequest(rpcRequest{JSONRPC: "2.0", ID: json.RawMessage(`2`), Method: "tools/list"})
	if listResp.Error != nil {
		t.Fatalf("tools/list error: %+v", listResp.Error)
	}

	params, _ := json.Marshal(map[string]any{
		"name":      "ojas_distill_log",
		"arguments": map[string]any{"raw_log": "[pretest] noise\nAssertionError: 1 !== 2 at app.ts:10\n"},
	})
	callResp := srv.HandleRequest(rpcRequest{JSONRPC: "2.0", ID: json.RawMessage(`3`), Method: "tools/call", Params: params})
	if callResp.Error != nil {
		t.Fatalf("tools/call error: %+v", callResp.Error)
	}

	// Test ServeStdio EOF and notification handling
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}` + "\n" +
		`{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"ping"}` + "\n")
	var out bytes.Buffer
	if err := srv.ServeStdio(in, &out); err != nil {
		t.Fatalf("ServeStdio returned error on EOF: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 responses (notification ignored), got %d: %s", len(lines), out.String())
	}
}

func TestCompactModelIndependentContext(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "demo.go"), []byte("package demo\nfunc UniqueCalculate(){ println(32421) }\n"), 0600); err != nil {
		t.Fatal(err)
	}
	eng, err := engine.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var contexts []string
	for _, detailed := range []bool{false, true} {
		// Use a fresh engine dir per arm so both calls evaluate Turn 1 identically
		// when comparing compact vs detailed transport encoding.
		armEng, err := engine.New(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		armSrv := Server{Engine: armEng}
		params, _ := json.Marshal(map[string]any{"name": "ojas_select_context", "arguments": map[string]any{"repo_path": repo, "query": "explain UniqueCalculate", "include_details": detailed}})
		result := armSrv.handleToolCall(json.RawMessage("1"), params)
		text := result.Result.(map[string]any)["content"].([]map[string]any)[0]["text"].(string)
		var res engine.OptimizeResult
		if err := json.Unmarshal([]byte(text), &res); err != nil {
			t.Fatal(err)
		}
		contexts = append(contexts, res.OptimizedContext)
		if res.Tokenizer != "heuristic" || strings.Count(res.OptimizedContext, "explain UniqueCalculate") != 1 || !strings.Contains(res.OptimizedContext, "32421") || (strings.Count(text, "32421") > 1) != detailed {
			t.Fatal(text)
		}
		recs, err := armEng.Analytics.List()
		if err != nil || len(recs) != 1 || recs[0].Model != "" || recs[0].Provider != "" || recs[0].HasInput {
			t.Fatal(recs, err)
		}
	}
	if contexts[0] != contexts[1] {
		t.Fatal("compact mode lost context")
	}
	_ = eng
}
