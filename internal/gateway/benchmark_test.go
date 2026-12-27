package gateway

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestGatewayPairs exercises both HTTP hops. The offline upstream extracts the
// answer from what it actually receives, and never fabricates provider usage.
func TestGatewayPairs(t *testing.T) {
	key := os.Getenv("OJAS_BENCH_OPENAI_KEY")
	cfg := Config{}
	live := key != ""
	if !live {
		key = "offline"
		location := regexp.MustCompile(`[\w/]+\.go:\d+`)
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var payload struct{ Messages []struct{ Content string } }
			if json.NewDecoder(r.Body).Decode(&payload) != nil || len(payload.Messages) < 2 {
				http.Error(w, "invalid messages", 400)
				return
			}
			answer := location.FindString(payload.Messages[len(payload.Messages)-1].Content)
			fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, answer)
		}))
		defer upstream.Close()
		cfg.OpenAIBaseURL = upstream.URL
	}
	gw := New(nil, cfg)
	server := httptest.NewServer(http.HandlerFunc(gw.HandleOpenAIChat))
	defer server.Close()
	for _, task := range []struct {
		want, prompt, content string
		compress              bool
	}{
		{"internal/selector/selector.go:42", "Return only the failing Go source path and line as path:line.", strings.Repeat("[debug] polling worker\n", 160) + "FAIL internal/selector/selector.go:42 expected 3 actual 4", true},
		{"internal/gateway/gateway.go:63", "Return only the failing Go source path and line as path:line.", strings.Repeat("[debug] polling worker\n", 160) + "FAIL internal/gateway/gateway.go:63 timeout", true},
		{"internal/engine/engine.go:87", "Return only the Optimize definition location as path:line.", "=== OJAS CONTEXT MANIFEST ===\nOptimize defined at internal/engine/engine.go:87\n" + strings.Repeat("// dependency error handling\n", 100), false},
	} {
		want := task.want
		t.Run(want, func(t *testing.T) {
			body, err := json.Marshal(map[string]any{"model": "gpt-4o-mini", "temperature": 0, "messages": []map[string]string{
				{"role": "system", "content": task.prompt},
				{"role": "user", "content": task.content},
			}})
			if err != nil {
				t.Fatal(err)
			}
			var estimates, reported [2]int
			for i, bypass := range []bool{true, false} {
				req, err := http.NewRequest("POST", server.URL+"/v1/chat/completions", bytes.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Authorization", "Bearer "+key)
				req.Header.Set("X-OJAS-Bypass", strconv.FormatBool(bypass))
				resp, err := server.Client().Do(req)
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				var result struct {
					Choices []struct{ Message struct{ Content string } }
					Usage   struct {
						Prompt int `json:"prompt_tokens"`
					}
				}
				if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&result) != nil || len(result.Choices) != 1 || strings.TrimSpace(result.Choices[0].Message.Content) != want {
					t.Fatalf("bypass=%t status=%d expected answer %q, got %v", bypass, resp.StatusCode, want, result.Choices)
				}
				estimates[i], err = strconv.Atoi(resp.Header.Get("X-OJAS-Optimized-Tokens"))
				if err != nil || resp.Header.Get("X-OJAS-Savings-Basis") != "estimated_context" {
					t.Fatal("missing gateway estimate")
				}
				reported[i] = result.Usage.Prompt
			}
			if estimates[1] <= 0 || (task.compress && estimates[1] >= estimates[0]) || (!task.compress && estimates[1] != estimates[0]) {
				t.Fatalf("unexpected estimate pair: %v", estimates)
			}
			t.Logf("estimated context %d -> %d, saved %d", estimates[0], estimates[1], estimates[0]-estimates[1])
			if live && reported[0] > 0 && reported[1] > 0 {
				t.Logf("provider prompt tokens %d -> %d, actual input delta %d", reported[0], reported[1], reported[0]-reported[1])
			} else {
				t.Log("provider savings unavailable")
			}
		})
	}
}
