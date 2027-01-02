package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/engine"
)

func TestAnthropicMessagesGateway(t *testing.T) {
	eng, err := engine.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	noise := strings.Repeat("[debug] polling worker\n", 80) + "FAIL pay.go:42 timeout"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "sk-ant-test" {
			t.Errorf("unexpected path/auth: %s %s", r.URL.Path, r.Header.Get("x-api-key"))
		}
		if !strings.Contains(string(raw), "80 times total") {
			t.Errorf("expected repeated debug lines compacted in request: %s", raw)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"msg_1","content":[{"type":"text","text":"ok"}],"usage":{"input_tokens":42,"output_tokens":7,"cache_read_input_tokens":10}}`)
	}))
	defer upstream.Close()

	gw := New(eng, Config{AnthropicBaseURL: upstream.URL})
	body, _ := json.Marshal(map[string]any{
		"model":      "claude-sonnet-4",
		"max_tokens": 256,
		"system":     "Be concise.",
		"messages": []any{
			map[string]any{"role": "user", "content": []any{
				map[string]any{"type": "tool_result", "tool_use_id": "t1", "content": noise},
			}},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(string(body)))
	req.Header.Set("x-api-key", "sk-ant-test")
	rr := httptest.NewRecorder()
	gw.HandleAnthropicMessages(rr, req)
	if rr.Code != http.StatusOK || rr.Header().Get("X-OJAS-Provider") != "anthropic" {
		t.Fatalf("unexpected response: %d %+v", rr.Code, rr.Header())
	}
	sum, err := eng.Analytics.Summarize()
	if err != nil || sum.InputReports != 1 || sum.ProviderReportedIn != 42 || sum.OutputTokens != 7 {
		t.Fatalf("unexpected analytics: %+v err=%v", sum, err)
	}
}
