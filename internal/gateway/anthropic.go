package gateway

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/analytics"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/distiller"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/security"
)

// HandleAnthropicMessages handles native Anthropic /v1/messages requests.
// Preserves system prompts, assistant turns, tool definitions, and x-api-key auth;
// compacts only repeated log spam inside user text / tool_result blocks.
func (g *Gateway) HandleAnthropicMessages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rawBody, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 20<<20))
	if err != nil {
		http.Error(w, "request body too large or unreadable", http.StatusBadRequest)
		return
	}
	var payload map[string]any
	dec := json.NewDecoder(bytes.NewReader(rawBody))
	dec.UseNumber()
	if !json.Valid(rawBody) || dec.Decode(&payload) != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	model, _ := payload["model"].(string)
	if model == "" {
		http.Error(w, "Supply the selected model", http.StatusBadRequest)
		return
	}
	bypass := strings.EqualFold(r.Header.Get("X-OJAS-Bypass"), "true")

	baselineText := extractAnthropicText(payload["messages"])
	var methods []string
	if !bypass {
		if msgs, ok := payload["messages"].([]any); ok {
			if changed := compactAnthropicMessages(msgs); changed {
				methods = []string{"duplicate_log_removal"}
			}
		}
	}
	optimizedText := extractAnthropicText(payload["messages"])
	baselineTok, optimizedTok, counter := analytics.EstimatePair(model, baselineText, optimizedText)
	saved := max(0, baselineTok-optimizedTok)
	pct := 0.0
	if baselineTok > 0 {
		pct = float64(int((float64(saved)/float64(baselineTok))*10000)) / 100.0
	}

	outBody := rawBody
	if len(methods) > 0 {
		outBody, _ = json.Marshal(payload)
	}
	targetURL := strings.TrimRight(g.Config.AnthropicBaseURL, "/") + "/v1/messages"
	upReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, targetURL, bytes.NewReader(outBody))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	upReq.Header.Set("Content-Type", "application/json")
	if v := r.Header.Get("anthropic-version"); v != "" {
		upReq.Header.Set("anthropic-version", v)
	} else {
		upReq.Header.Set("anthropic-version", "2023-06-01")
	}
	if key := r.Header.Get("x-api-key"); key != "" {
		upReq.Header.Set("x-api-key", key)
	} else if auth := r.Header.Get("Authorization"); auth != "" {
		upReq.Header.Set("Authorization", auth)
	} else if key, err := security.LoadSecret("ojas-layer", "anthropic"); err == nil && key != "" {
		upReq.Header.Set("x-api-key", key)
	}

	resp, err := g.Client.Do(upReq)
	if err != nil {
		http.Error(w, fmt.Sprintf("upstream error: %v", err), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	w.Header().Set("X-OJAS-Savings-Basis", "estimated_context")
	w.Header().Set("X-OJAS-Tokenizer", counter)
	w.Header().Set("X-OJAS-Provider", "anthropic")
	w.Header().Set("X-OJAS-Baseline-Tokens", fmt.Sprintf("%d", baselineTok))
	w.Header().Set("X-OJAS-Optimized-Tokens", fmt.Sprintf("%d", optimizedTok))
	w.Header().Set("X-OJAS-Tokens-Saved", fmt.Sprintf("%d", saved))
	w.Header().Set("X-OJAS-Reduction-Pct", fmt.Sprintf("%.2f", pct))
	if bypass {
		w.Header().Set("X-OJAS-Bypassed", "true")
	}
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}

	respBytes, _ := io.ReadAll(resp.Body)
	var anthResp struct {
		Usage *struct {
			InputTokens          *int `json:"input_tokens"`
			OutputTokens         *int `json:"output_tokens"`
			CacheReadInputTokens int  `json:"cache_read_input_tokens"`
		} `json:"usage"`
	}
	var report usageReport
	if json.Unmarshal(respBytes, &anthResp) == nil && anthResp.Usage != nil {
		report.Input = anthResp.Usage.InputTokens
		report.Output = anthResp.Usage.OutputTokens
		report.Details.Cached = anthResp.Usage.CacheReadInputTokens
	}
	_ = g.recordGatewayUsage("anthropic", model, baselineTok, optimizedTok, report, methods, bypass)

	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(respBytes)
}

func extractAnthropicText(raw any) string {
	msgs, ok := raw.([]any)
	if !ok {
		return ""
	}
	var sb strings.Builder
	for _, m := range msgs {
		mm, ok := m.(map[string]any)
		if !ok {
			continue
		}
		switch c := mm["content"].(type) {
		case string:
			sb.WriteString(c)
			sb.WriteString("\n")
		case []any:
			for _, block := range c {
				bm, ok := block.(map[string]any)
				if !ok {
					continue
				}
				if t, ok := bm["text"].(string); ok {
					sb.WriteString(t)
					sb.WriteString("\n")
				} else if tr, ok := bm["content"].(string); ok {
					sb.WriteString(tr)
					sb.WriteString("\n")
				}
			}
		}
	}
	return sb.String()
}

func compactAnthropicMessages(msgs []any) bool {
	changed := false
	for _, m := range msgs {
		mm, ok := m.(map[string]any)
		if !ok || mm["role"] != "user" {
			continue
		}
		switch c := mm["content"].(type) {
		case string:
			compact := distiller.CompactRepeats(c)
			if compact != c {
				mm["content"] = compact
				changed = true
			}
		case []any:
			for _, block := range c {
				bm, ok := block.(map[string]any)
				if !ok {
					continue
				}
				if bm["type"] == "text" {
					if s, ok := bm["text"].(string); ok {
						if compact := distiller.CompactRepeats(s); compact != s {
							bm["text"] = compact
							changed = true
						}
					}
				} else if bm["type"] == "tool_result" {
					if s, ok := bm["content"].(string); ok {
						if compact := distiller.CompactRepeats(s); compact != s {
							bm["content"] = compact
							changed = true
						}
					}
				}
			}
		}
	}
	return changed
}
