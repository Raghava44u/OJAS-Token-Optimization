package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type sessionBannerState struct {
	FirstPromptShown bool `json:"first_prompt_shown"`
}

type userConfig struct {
	InputCostPerMillion float64 `json:"input_cost_per_million"`
}

// loadInputCostPerMillion reads an optional user-configured rate from env or ~/.ojas/config.json.
// Returns 0 if unconfigured so OJAS never fabricates pricing claims.
func (e *Engine) loadInputCostPerMillion() float64 {
	if raw := strings.TrimSpace(os.Getenv("OJAS_INPUT_COST_PER_M")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v > 0 {
			return v
		}
	}
	b, err := os.ReadFile(filepath.Join(e.HomeDir, "config.json"))
	if err != nil {
		return 0
	}
	var cfg userConfig
	if json.Unmarshal(b, &cfg) == nil && cfg.InputCostPerMillion > 0 {
		return cfg.InputCostPerMillion
	}
	return 0
}

// FormatSummaryBanner emits the full Baseline/Used/Saved banner on the FIRST prompt
// of a session, and a compact Saved-only banner on subsequent prompts.
func (e *Engine) FormatSummaryBanner(baselineTok, usedTok, savedTok int, reductionPct float64) string {
	statePath := filepath.Join(e.HomeDir, "session_state.json")
	var st sessionBannerState
	if b, err := os.ReadFile(statePath); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	isFirst := !st.FirstPromptShown
	if isFirst {
		st.FirstPromptShown = true
		_ = os.MkdirAll(e.HomeDir, 0755)
		if data, err := json.Marshal(st); err == nil {
			_ = os.WriteFile(statePath, data, 0600)
		}
	}

	costSuffix := ""
	if rate := e.loadInputCostPerMillion(); rate > 0 && savedTok > 0 {
		costSaved := (float64(savedTok) / 1_000_000.0) * rate
		costSuffix = fmt.Sprintf(" | Est. cost saved: $%.4f", costSaved)
	}
	if isFirst {
		return fmt.Sprintf("[OJAS Session Start] Baseline: %d tok | Used: %d tok | Saved: %d tok (%.2f%%)%s",
			baselineTok, usedTok, savedTok, reductionPct, costSuffix)
	}
	return fmt.Sprintf("[OJAS] Saved: %d tok (%.2f%%)%s", savedTok, reductionPct, costSuffix)
}
