package gateway

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/engine"
)

func TestGatewayOptimizationAndBypass(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "chatcmpl-test",
			"usage": map[string]any{
				"prompt_tokens":     120,
				"completion_tokens": 20,
			},
			"choices": []map[string]any{{"message": map[string]any{"role": "assistant", "content": "ok"}}},
		})
	}))
	defer upstream.Close()

	eng, _ := engine.New(t.TempDir())
	gw := New(eng, Config{OpenAIBaseURL: upstream.URL})

	body := map[string]any{
		"model": "gpt-4o",
		"messages": []map[string]string{
			{"role": "system", "content": "You are a coder."},
			{"role": "user", "content": "Turn 1 long discussion about unrelated UI CSS styles and components."},
			{"role": "assistant", "content": "Turn 1 reply with verbose explanation."},
			{"role": "user", "content": "Fix applyCoupon"},
		},
	}
	b, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(b))
	rec := httptest.NewRecorder()
	gw.HandleOpenAIChat(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("X-OJAS-Provider") != "openai" {
		t.Fatalf("missing X-OJAS-Provider header")
	}

	// Test bypass header
	req2 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(b))
	req2.Header.Set("X-OJAS-Bypass", "true")
	rec2 := httptest.NewRecorder()
	gw.HandleOpenAIChat(rec2, req2)
	if rec2.Header().Get("X-OJAS-Bypassed") != "true" {
		t.Fatalf("expected X-OJAS-Bypassed=true")
	}
}
