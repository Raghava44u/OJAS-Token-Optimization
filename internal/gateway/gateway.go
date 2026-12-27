package gateway

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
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

	rawBody, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 20<<20))
	if err != nil {
		http.Error(w, "request body too large or unreadable", http.StatusBadRequest)
		return
	}

	var payload map[string]any
	decoder := json.NewDecoder(bytes.NewReader(rawBody))
	decoder.UseNumber()
	if !json.Valid(rawBody) || decoder.Decode(&payload) != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}

	model, _ := payload["model"].(string)
	if model == "" {
		http.Error(w, "Supply the selected model", http.StatusBadRequest)
		return
	}
	provider := detectProvider(r.Header.Get("X-OJAS-Provider"), model)
	bypass := strings.EqualFold(r.Header.Get("X-OJAS-Bypass"), "true")

	baselineText := extractMessagesText(payload["messages"])

	var methods []string
	if !bypass {
		if msgs, ok := payload["messages"].([]any); ok && len(msgs) > 0 {
			optimizedMsgs, applied := optimizeChatMessages(msgs)
			payload["messages"] = optimizedMsgs
			methods = applied
		}
	}

	optimizedText := extractMessagesText(payload["messages"])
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
	targetURL := g.upstreamURL(provider, "/v1/chat/completions")
	if targetURL == "" {
		http.Error(w, "Specify a supported X-OJAS-Provider or configure a compatible upstream and select custom. MCP does not route API traffic.", http.StatusBadRequest)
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

	w.Header().Set("X-OJAS-Savings-Basis", "estimated_context")
	w.Header().Set("X-OJAS-Tokenizer", counter)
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
		var observer streamUsage
		stream := io.TeeReader(resp.Body, &observer)
		w.WriteHeader(resp.StatusCode)
		if flusher, ok := w.(http.Flusher); ok {
			buf := make([]byte, 4096)
			for {
				n, readErr := stream.Read(buf)
				if n > 0 {
					_, _ = w.Write(buf[:n])
					flusher.Flush()
				}
				if readErr != nil {
					break
				}
			}
		} else {
			_, _ = io.Copy(w, stream)
		}
		_ = g.recordGatewayUsage(provider, model, baselineTok, optimizedTok, observer.usage, methods, bypass)
		return
	}

	respBytes, _ := io.ReadAll(resp.Body)
	var usage usageReport
	usage.read(respBytes)
	_ = g.recordGatewayUsage(provider, model, baselineTok, optimizedTok, usage, methods, bypass)

	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(respBytes)
}

func (g *Gateway) recordGatewayUsage(provider, model string, baseIn, optIn int, usage usageReport, methods []string, bypass bool) error {
	if g.Engine == nil || g.Engine.Analytics == nil {
		return nil
	}

	return g.Engine.Analytics.Record(analytics.RequestRecord{
		RequestID:           fmt.Sprintf("gw_%d", time.Now().UnixNano()),
		Timestamp:           time.Now().UTC(),
		Project:             "gateway",
		Environment:         "api-gateway",
		Provider:            provider,
		Model:               model,
		EstimatedBaselineIn: baseIn,
		OptimizedIn:         optIn,
		HasInput:            usage.Input != nil,
		HasOutput:           usage.Output != nil,
		ProviderReportedIn:  value(usage.Input),
		CachedInputTokens:   usage.Details.Cached,
		OutputTokens:        value(usage.Output),
		TotalTokens:         value(usage.Input) + value(usage.Output),

		OptimizationMethods: methods,
		Bypassed:            bypass,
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
	case strings.HasPrefix(m, "gpt-"), strings.HasPrefix(m, "o1-"), strings.HasPrefix(m, "o3-"), strings.HasPrefix(m, "o4-"), m == "o1", m == "o3":
		return "openai"
	case strings.HasPrefix(m, "gemini-"):
		return "gemini"
	case strings.HasPrefix(m, "deepseek-"):
		return "deepseek"
	default:
		return ""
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
	out := append([]any(nil), msgs...)
	var methods []string
	for i, m := range msgs {
		mm, ok := m.(map[string]any)
		if !ok || (mm["role"] != "user" && mm["role"] != "tool") {
			continue
		}
		content, ok := mm["content"].(string)
		if !ok {
			continue
		}
		compact := distiller.CompactRepeats(content)
		if compact == content {
			continue
		}
		clone := maps.Clone(mm)
		clone["content"] = compact
		out[i] = clone
		methods = []string{"duplicate_log_removal"}
	}
	return out, methods
}
