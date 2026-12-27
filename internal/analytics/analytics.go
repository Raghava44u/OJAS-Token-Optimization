package analytics

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ModelPricing holds USD per 1M tokens for input, cached input, and output.
type ModelPricing struct {
	InputPer1M      float64 `json:"input_per_1m"`
	CachedInput1M   float64 `json:"cached_input_per_1m"`
	OutputPer1M     float64 `json:"output_per_1m"`
}

var DefaultPricing = map[string]ModelPricing{
	"gpt-4o":                   {InputPer1M: 2.50, CachedInput1M: 1.25, OutputPer1M: 10.00},
	"gpt-4o-mini":              {InputPer1M: 0.15, CachedInput1M: 0.075, OutputPer1M: 0.60},
	"claude-sonnet-4-20250514": {InputPer1M: 3.00, CachedInput1M: 0.30, OutputPer1M: 15.00},
	"claude-3-5-sonnet-latest": {InputPer1M: 3.00, CachedInput1M: 0.30, OutputPer1M: 15.00},
	"gemini-2.5-flash":         {InputPer1M: 0.15, CachedInput1M: 0.0375, OutputPer1M: 0.60},
	"deepseek-chat":            {InputPer1M: 0.27, CachedInput1M: 0.07, OutputPer1M: 1.10},
	"deepseek-coder":           {InputPer1M: 0.14, CachedInput1M: 0.07, OutputPer1M: 0.28},
}

// RequestRecord stores full telemetry for a single optimized request.
type RequestRecord struct {
	RequestID             string    `json:"request_id"`
	Timestamp             time.Time `json:"timestamp"`
	Project               string    `json:"project"`
	Environment           string    `json:"environment"`
	Provider              string    `json:"provider"`
	Model                 string    `json:"model"`
	EstimatedBaselineIn   int       `json:"estimated_baseline_input_tokens"`
	OptimizedIn           int       `json:"optimized_input_tokens"`
	ProviderReportedIn    int       `json:"provider_reported_input_tokens"`
	CachedInputTokens     int       `json:"cached_input_tokens"`
	OutputTokens          int       `json:"output_tokens"`
	TotalTokens           int       `json:"total_tokens"`
	TokensSaved           int       `json:"tokens_saved"`
	ReductionPercent      float64   `json:"reduction_percent"`
	ActualCostUSD         float64   `json:"actual_cost_usd"`
	EstimatedBaselineCost float64   `json:"estimated_baseline_cost_usd"`
	CostSavedUSD          float64   `json:"cost_saved_usd"`
	OptimizationMethods   []string  `json:"optimization_methods"`
	OptimizationMs        float64   `json:"optimization_overhead_ms"`
	RetrievalCount        int       `json:"retrieval_requests"`
	Bypassed              bool      `json:"bypassed"`
}

// Summary aggregates metrics across all recorded requests.
type Summary struct {
	TotalRequests          int                `json:"total_requests"`
	TotalBaselineTokens    int                `json:"total_baseline_tokens"`
	TotalOptimizedTokens   int                `json:"total_optimized_tokens"`
	TotalTokensSaved       int                `json:"total_tokens_saved"`
	AvgReductionPercent    float64            `json:"avg_reduction_percent"`
	TotalActualCostUSD     float64            `json:"total_actual_cost_usd"`
	TotalBaselineCostUSD   float64            `json:"total_baseline_cost_usd"`
	TotalCostSavedUSD      float64            `json:"total_cost_saved_usd"`
	ByModel                map[string]int     `json:"by_model"`
	ByProject              map[string]int     `json:"by_project"`
}

var tokenSplitRe = regexp.MustCompile(`[A-Za-z0-9_]+|[^\sA-Za-z0-9_]`)

// EstimateTokens estimates token counts using model-family heuristics.
func EstimateTokens(model, text string) int {
	if text == "" {
		return 0
	}
	chunks := tokenSplitRe.FindAllString(text, -1)
	charFactor := 4.0
	if strings.Contains(strings.ToLower(model), "claude") {
		charFactor = 3.8
	}
	est := math.Round((float64(len(text))/charFactor + float64(len(chunks))*1.12) / 2.0)
	if est < 1 {
		return 1
	}
	return int(est)
}

// CalculateCosts computes actual and baseline USD costs for a request.
func CalculateCosts(model string, baselineIn, actualIn, cachedIn, out int) (actualCost, baselineCost, saved float64) {
	p, ok := DefaultPricing[model]
	if !ok {
		p = ModelPricing{InputPer1M: 2.50, CachedInput1M: 1.25, OutputPer1M: 10.00}
	}
	uncachedIn := max(0, actualIn-cachedIn)
	actualCost = (float64(uncachedIn)*p.InputPer1M + float64(cachedIn)*p.CachedInput1M + float64(out)*p.OutputPer1M) / 1_000_000.0
	baselineCost = (float64(baselineIn)*p.InputPer1M + float64(out)*p.OutputPer1M) / 1_000_000.0
	saved = max(0.0, baselineCost-actualCost)
	return math.Round(actualCost*1e6) / 1e6, math.Round(baselineCost*1e6) / 1e6, math.Round(saved*1e6) / 1e6
}

// Store persists RequestRecords locally in JSONL format.
type Store struct {
	mu   sync.Mutex
	path string
}

// NewStore initializes a local analytics store.
func NewStore(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	return &Store{path: path}, nil
}

// Record appends a RequestRecord after computing TokensSaved and ReductionPercent.
func (s *Store) Record(rec RequestRecord) error {
	if rec.EstimatedBaselineIn > 0 && !rec.Bypassed {
		usedIn := rec.OptimizedIn
		if rec.ProviderReportedIn > 0 {
			usedIn = rec.ProviderReportedIn
		}
		rec.TokensSaved = max(0, rec.EstimatedBaselineIn-usedIn)
		rec.ReductionPercent = math.Round((float64(rec.TokensSaved)/float64(rec.EstimatedBaselineIn))*10000) / 100
	}
	if rec.Timestamp.IsZero() {
		rec.Timestamp = time.Now().UTC()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return err
}

// List returns all recorded requests.
func (s *Store) List() ([]RequestRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []RequestRecord
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var rec RequestRecord
		if err := json.Unmarshal([]byte(line), &rec); err == nil {
			out = append(out, rec)
		}
	}
	return out, nil
}

// Summarize aggregates all recorded metrics.
func (s *Store) Summarize() (Summary, error) {
	recs, err := s.List()
	if err != nil {
		return Summary{}, err
	}
	sum := Summary{
		ByModel:   make(map[string]int),
		ByProject: make(map[string]int),
	}
	for _, r := range recs {
		sum.TotalRequests++
		sum.TotalBaselineTokens += r.EstimatedBaselineIn
		inTok := r.OptimizedIn
		if r.ProviderReportedIn > 0 {
			inTok = r.ProviderReportedIn
		}
		sum.TotalOptimizedTokens += inTok
		sum.TotalTokensSaved += r.TokensSaved
		sum.TotalActualCostUSD += r.ActualCostUSD
		sum.TotalBaselineCostUSD += r.EstimatedBaselineCost
		sum.TotalCostSavedUSD += r.CostSavedUSD
		if r.Model != "" {
			sum.ByModel[r.Model] += r.TokensSaved
		}
		if r.Project != "" {
			sum.ByProject[r.Project] += r.TokensSaved
		}
	}
	if sum.TotalBaselineTokens > 0 {
		sum.AvgReductionPercent = math.Round((float64(sum.TotalTokensSaved)/float64(sum.TotalBaselineTokens))*10000) / 100
	}
	sum.TotalActualCostUSD = math.Round(sum.TotalActualCostUSD*1e6) / 1e6
	sum.TotalBaselineCostUSD = math.Round(sum.TotalBaselineCostUSD*1e6) / 1e6
	sum.TotalCostSavedUSD = math.Round(sum.TotalCostSavedUSD*1e6) / 1e6
	return sum, nil
}

// Clear deletes all recorded request history.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := os.Remove(s.path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// ExportCSV writes analytics records as CSV.
func (s *Store) ExportCSV() (string, error) {
	recs, err := s.List()
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	w := csv.NewWriter(&sb)
	_ = w.Write([]string{
		"request_id", "timestamp", "project", "provider", "model",
		"baseline_input_tokens", "optimized_input_tokens", "tokens_saved",
		"reduction_percent", "actual_cost_usd", "cost_saved_usd", "methods",
	})
	for _, r := range recs {
		_ = w.Write([]string{
			r.RequestID,
			r.Timestamp.Format(time.RFC3339),
			r.Project,
			r.Provider,
			r.Model,
			fmt.Sprintf("%d", r.EstimatedBaselineIn),
			fmt.Sprintf("%d", r.OptimizedIn),
			fmt.Sprintf("%d", r.TokensSaved),
			fmt.Sprintf("%.2f", r.ReductionPercent),
			fmt.Sprintf("%.6f", r.ActualCostUSD),
			fmt.Sprintf("%.6f", r.CostSavedUSD),
			strings.Join(r.OptimizationMethods, "|"),
		})
	}
	w.Flush()
	return sb.String(), w.Error()
}
