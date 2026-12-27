package mcp

import (
	"encoding/json"
	"testing"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/engine"
)

func TestMCPInitializeAndToolsList(t *testing.T) {
	eng, _ := engine.New(t.TempDir())
	srv := &Server{Engine: eng}

	resp := srv.HandleRequest(rpcRequest{JSONRPC: "2.0", ID: 1, Method: "initialize"})
	if resp.Error != nil {
		t.Fatalf("initialize error: %+v", resp.Error)
	}

	listResp := srv.HandleRequest(rpcRequest{JSONRPC: "2.0", ID: 2, Method: "tools/list"})
	if listResp.Error != nil {
		t.Fatalf("tools/list error: %+v", listResp.Error)
	}

	params, _ := json.Marshal(map[string]any{
		"name":      "ojas_distill_log",
		"arguments": map[string]any{"raw_log": "[pretest] noise\nAssertionError: 1 !== 2 at app.ts:10\n"},
	})
	callResp := srv.HandleRequest(rpcRequest{JSONRPC: "2.0", ID: 3, Method: "tools/call", Params: params})
	if callResp.Error != nil {
		t.Fatalf("tools/call error: %+v", callResp.Error)
	}
}
