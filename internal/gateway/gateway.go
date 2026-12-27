package gateway

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/analytics"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/distiller"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/engine"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/security"
)

// Config configures the local AI Gateway.
type Config struct {
	OpenAIBaseURL     string
	AnthropicBaseURL  string
	DeepSeekBaseURL   string
	GeminiBaseURL     string
	OllamaBaseURL     string
	GatewayToken      string
	CompatibleBaseURL string
}

// Gateway proxies AI requests through OJAS-Layer optimization to the chosen provider.
type Gateway struct {
	Engine *engine.Engine
	Config Config
	Client *http.Client
}

// New creates a Gateway with sensible upstream defaults.
func New(eng *engine.Engine, cfg Config) *Gateway {
	if cfg.OpenAIBaseURL == "" {
		cfg.OpenAIBaseURL = "https://api.openai.com"
	}
	if cfg.AnthropicBaseURL == "" {
		cfg.AnthropicBaseURL = "https://api.anthropic.com"
	}
	if cfg.DeepSeekBaseURL == "" {
		cfg.DeepSeekBaseURL = "https://api.deepseek.com"
	}
	if cfg.GeminiBaseURL == "" {
		cfg.GeminiBaseURL = "https://generativelanguage.googleapis.com"
	}
	if cfg.OllamaBaseURL == "" {
		cfg.OllamaBaseURL = "http://127.0.0.1:11434"
	}
	return &Gateway{
		Engine: eng,
		Config: cfg,
		Client: &http.Client{Timeout: 120 * time.Second},
	}
}

// HandleOpenAIChat handles OpenAI-compatible /v1/chat/completions (also DeepSeek & Ollama).
func (g *Gateway) HandleOpenAIChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}

	var payload map[string]any
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}

	model, _ := payload["model"].(string)
	if model == "" {
		model = "gpt-4o"
	}
	provider := detectProvider(r.Header.Get("X-OJAS-Provider"), model)
	bypass := strings.EqualFold(r.Header.Get("X-OJAS-Bypass"), "true")

	baselineText := extractMessagesText(payload["messages"])
	baselineTok := analytics.EstimateTokens(model, baselineText)

	var methods []string
	if !bypass {
		if msgs, ok := payload["messages"].([]any); ok && len(msgs) > 0 {
			optimizedMsgs, applied := optimizeChatMessages(msgs)
			payload["messages"] = optimizedMsgs
			methods = applied
		}
	}

	optimizedText := extractMessagesText(payload["messages"])
	optimizedTok := analytics.EstimateTokens(model, optimizedText)
	saved := max(0, baselineTok-optimizedTok)
	pct := 0.0
	if baselineTok > 0 {
		pct = float64(int((float64(saved)/float64(baselineTok))*10000)) / 100.0
	}

	outBody, _ := json.Marshal(payload)
	targetURL := g.upstreamURL(provider, "/v1/chat/completions")
	if targetURL == "" {
		http.Error(w, "This provider is available through MCP. For gateway use, configure an OpenAI-compatible upstream and select X-OJAS-Provider: custom.", http.StatusBadRequest)
		return
	}

	upReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, targetURL, bytes.NewReader(outBody))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	upReq.Header.Set("Content-Type", "application/json")
	if auth := r.Header.Get("Authorization"); auth != "" {
		upReq.Header.Set("Authorization", auth)
	} else if key, err := security.LoadSecret("ojas-layer", provider); err == nil && key != "" {
		upReq.Header.Set("Authorization", "Bearer "+key)
	}

	resp, err := g.Client.Do(upReq)
	if err != nil {
		http.Error(w, fmt.Sprintf("upstream error: %v", err), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	// Disclose optimization metadata in response headers
	w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	w.Header().Set("X-OJAS-Provider", provider)
	w.Header().Set("X-OJAS-Baseline-Tokens", fmt.Sprintf("%d", baselineTok))
	w.Header().Set("X-OJAS-Optimized-Tokens", fmt.Sprintf("%d", optimizedTok))
	w.Header().Set("X-OJAS-Tokens-Saved", fmt.Sprintf("%d", saved))
	w.Header().Set("X-OJAS-Reduction-Pct", fmt.Sprintf("%.2f", pct))
	if bypass {
		w.Header().Set("X-OJAS-Bypassed", "true")
	}

	isStream, _ := payload["stream"].(bool)
	if isStream || strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		w.WriteHeader(resp.StatusCode)
		if flusher, ok := w.(http.Flusher); ok {
			buf := make([]byte, 4096)
			for {
				n, readErr := resp.Body.Read(buf)
				if n > 0 {
					_, _ = w.Write(buf[:n])
					flusher.Flush()
				}
				if readErr != nil {
					break
				}
			}
		} else {
			_, _ = io.Copy(w, resp.Body)
		}
		_ = g.recordGatewayUsage(provider, model, baselineTok, optimizedTok, 0, 0, 0, methods, bypass)
		return
	}

	respBytes, _ := io.ReadAll(resp.Body)
	var respJSON map[string]any
	var reportedIn, cachedIn, outTok int
	if json.Unmarshal(respBytes, &respJSON) == nil {
		if usage, ok := respJSON["usage"].(map[string]any); ok {
			if v, ok := usage["prompt_tokens"].(float64); ok {
				reportedIn = int(v)
			}
			if v, ok := usage["completion_tokens"].(float64); ok {
				outTok = int(v)
			}
			if det, ok := usage["prompt_tokens_details"].(map[string]any); ok {
				if v, ok := det["cached_tokens"].(float64); ok {
					cachedIn = int(v)
				}
			}
		}
	}
	_ = g.recordGatewayUsage(provider, model, baselineTok, optimizedTok, reportedIn, cachedIn, outTok, methods, bypass)

	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(respBytes)
}

func (g *Gateway) recordGatewayUsage(provider, model string, baseIn, optIn, repIn, cachedIn, outTok int, methods []string, bypass bool) error {
	if g.Engine == nil || g.Engine.Analytics == nil {
		return nil
	}
	actualIn := optIn
	if repIn > 0 {
		actualIn = repIn
	}
	actualCost, baseCost, costSaved := analytics.CalculateCosts(model, baseIn, actualIn, cachedIn, outTok)
	return g.Engine.Analytics.Record(analytics.RequestRecord{
		RequestID:             fmt.Sprintf("gw_%d", time.Now().UnixNano()),
		Timestamp:             time.Now().UTC(),
		Project:               "gateway",
		Environment:           "api-gateway",
		Provider:              provider,
		Model:                 model,
		EstimatedBaselineIn:   baseIn,
		OptimizedIn:           optIn,
		ProviderReportedIn:    repIn,
		CachedInputTokens:     cachedIn,
		OutputTokens:          outTok,
		TotalTokens:           actualIn + outTok,
		ActualCostUSD:         actualCost,
		EstimatedBaselineCost: baseCost,
		CostSavedUSD:          costSaved,
		OptimizationMethods:   methods,
		Bypassed:              bypass,
	})
}

func (g *Gateway) upstreamURL(provider, path string) string {
	switch provider {
	case "deepseek":
		return strings.TrimRight(g.Config.DeepSeekBaseURL, "/") + path
	case "ollama":
		return strings.TrimRight(g.Config.OllamaBaseURL, "/") + path
	case "anthropic":
		return ""
	case "gemini":
		return strings.TrimRight(g.Config.GeminiBaseURL, "/") + "/v1beta/openai/chat/completions"
	case "custom":
		u, err := url.Parse(g.Config.CompatibleBaseURL)
		if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return ""
		}
		ip := net.ParseIP(u.Hostname())
		if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || ip != nil && ip.IsLoopback())) {
			return ""
		}
		return strings.TrimRight(u.String(), "/") + "/chat/completions"
	case "openai":
		return strings.TrimRight(g.Config.OpenAIBaseURL, "/") + path
	default:
		return ""
	}
}

func detectProvider(headerProvider, model string) string {
	if headerProvider != "" {
		return strings.ToLower(headerProvider)
	}
	m := strings.ToLower(model)
	switch {
	case strings.Contains(m, "claude"):
		return "anthropic"
	case strings.Contains(m, "deepseek"):
		return "deepseek"
	case strings.Contains(m, "gemini"):
		return "gemini"
	case strings.Contains(m, "llama") || strings.Contains(m, "qwen") || strings.Contains(m, "mistral"):
		return "ollama"
	default:
		return "openai"
	}
}

func extractMessagesText(raw any) string {
	msgs, ok := raw.([]any)
	if !ok {
		return ""
	}
	var sb strings.Builder
	for _, m := range msgs {
		if mm, ok := m.(map[string]any); ok {
			if c, ok := mm["content"].(string); ok {
				sb.WriteString(c)
				sb.WriteString("\n")
			}
		}
	}
	return sb.String()
}

func optimizeChatMessages(msgs []any) ([]any, []string) {
	var methods []string
	out := make([]any, 0, len(msgs))
	// Keep system prompt & latest 2 turns intact, distill noisy logs in user/tool turns,
	// and summarize older intermediate turns into a compact delta line.
	var oldSummary []string
	for i, m := range msgs {
		mm, ok := m.(map[string]any)
		if !ok {
			out = append(out, m)
			continue
		}
		role, _ := mm["role"].(string)
		content, _ := mm["content"].(string)

		if role == "system" || i >= len(msgs)-2 {
			if strings.Contains(content, "\x1b[") || strings.Contains(content, "node:internal/") || len(content) > 2500 {
				dr := distiller.Distill(content)
				if dr.DistilledChars > 0 && dr.DistilledChars < len(content) {
					clone := cloneMap(mm)
					clone["content"] = security.RedactSecrets(dr.Distilled)
					out = append(out, clone)
					methods = appendUnique(methods, "log_distiller")
					continue
				}
			}
			clone := cloneMap(mm)
			clone["content"] = security.RedactSecrets(content)
			out = append(out, clone)
			continue
		}

		// Fold older turns into a single Base+Delta summary
		snippet := strings.TrimSpace(content)
		if len(snippet) > 120 {
			snippet = snippet[:120] + "..."
		}
		oldSummary = append(oldSummary, fmt.Sprintf("[%s] %s", role, snippet))
		methods = appendUnique(methods, "base_delta_manifest")
	}

	if len(oldSummary) > 0 {
		deltaMsg := map[string]any{
			"role":    "system",
			"content": "OJAS_DELTA_HISTORY: " + strings.Join(oldSummary, " | "),
		}
		// Insert after initial system prompt if present
		if len(out) > 0 {
			if first, ok := out[0].(map[string]any); ok && first["role"] == "system" {
				out = append([]any{out[0], deltaMsg}, out[1:]...)
				return out, methods
			}
		}
		out = append([]any{deltaMsg}, out...)
	}
	return out, methods
}

func cloneMap(m map[string]any) map[string]any {
	c := make(map[string]any, len(m))
	for k, v := range m {
		c[k] = v
	}
	return c
}

func appendUnique(s []string, v string) []string {
	for _, x := range s {
		if x == v {
			return s
		}
	}
	return append(s, v)
}
