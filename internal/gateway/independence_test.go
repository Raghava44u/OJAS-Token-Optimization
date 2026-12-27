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

func TestProviderAndMessages(t *testing.T) {
	eng, err := engine.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const stream = "data: {\"usage\":{\"prompt_tokens\":123,\"completion_tokens\":0}}\r\n\r\ndata: [DONE]\n\n"
	noise := strings.Repeat("[trace] duplicate line\n", 80)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body struct {
			Model    string
			Messages []struct {
				Role    string
				Content any
			}
		}
		if json.Unmarshal(raw, &body) != nil || body.Model != "custom/unknown" || !strings.Contains(string(raw), "9007199254740993") || len(body.Messages) != 5 || body.Messages[0].Content != noise || body.Messages[1].Content != noise || body.Messages[2].Content != nil || !strings.Contains(string(raw), "image_url") || !strings.Contains(string(raw), "80 times") || r.Header.Get("Authorization") != "Bearer synthetic" {
			t.Errorf("modified protected fields %s", raw)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, stream)
	}))
	defer upstream.Close()
	gw := New(eng, Config{CompatibleBaseURL: upstream.URL})
	body, _ := json.Marshal(map[string]any{"model": "custom/unknown", "seed": int64(9007199254740993), "stream": true, "messages": []any{
		map[string]any{"role": "system", "content": noise}, map[string]any{"role": "developer", "content": noise},
		map[string]any{"role": "assistant", "content": nil, "tool_calls": []any{}},
		map[string]any{"role": "user", "content": []any{map[string]string{"type": "image_url"}}},
		map[string]any{"role": "tool", "tool_call_id": "a", "content": noise},
	}})
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(string(body)))
	req.Header.Set("X-OJAS-Provider", "custom")
	req.Header.Set("Authorization", "Bearer synthetic")
	rr := httptest.NewRecorder()
	gw.HandleOpenAIChat(rr, req)
	sum, err := eng.Analytics.Summarize()
	if err != nil || rr.Body.String() != stream || sum.InputReports != 1 || sum.OutputReports != 1 || sum.ProviderReportedIn != 123 || sum.OutputTokens != 0 {
		t.Fatal(rr.Body.String(), sum, err)
	}
	for _, input := range []string{`{}`, `{"model":"unrecognized"}`, `{"model":"grok-test"}`, `{"model":"claude-test"}`} {
		rec := httptest.NewRecorder()
		gw.HandleOpenAIChat(rec, httptest.NewRequest("POST", "/", strings.NewReader(input)))
		if rec.Code != 400 {
			t.Errorf("unexpected fallback for %s", input)
		}
	}
}
