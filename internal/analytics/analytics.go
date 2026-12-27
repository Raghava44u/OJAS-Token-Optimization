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

	"github.com/tiktoken-go/tokenizer"
)

// RequestRecord stores full telemetry for a single optimized request.
type RequestRecord struct {
	HasInput            bool      `json:"has_reported_input"`
	HasOutput           bool      `json:"has_reported_output"`
	SavingsBasis        string    `json:"savings_basis"`
	RequestID           string    `json:"request_id"`
	Timestamp           time.Time `json:"timestamp"`
	Project             string    `json:"project"`
	Environment         string    `json:"environment"`
	Provider            string    `json:"provider"`
	Model               string    `json:"model"`
	EstimatedBaselineIn int       `json:"estimated_baseline_input_tokens"`
	OptimizedIn         int       `json:"optimized_input_tokens"`
	ProviderReportedIn  int       `json:"provider_reported_input_tokens"`
	CachedInputTokens   int       `json:"cached_input_tokens"`
	OutputTokens        int       `json:"output_tokens"`
	TotalTokens         int       `json:"total_tokens"`
	TokensSaved         int       `json:"tokens_saved"`
	ReductionPercent    float64   `json:"reduction_percent"`
	OptimizationMethods []string  `json:"optimization_methods"`
	OptimizationMs      float64   `json:"optimization_overhead_ms"`
	RetrievalCount      int       `json:"retrieval_requests"`
	Bypassed            bool      `json:"bypassed"`
}

// Summary aggregates metrics across all recorded requests.
type Summary struct {
	InputReports         int            `json:"input_reports"`
	OutputReports        int            `json:"output_reports"`
	OutputTokens         int            `json:"provider_reported_output_tokens"`
	SavingsBasis         string         `json:"savings_basis"`
	ProviderReportedIn   int            `json:"provider_reported_input_tokens"`
	TotalRequests        int            `json:"total_requests"`
	TotalBaselineTokens  int            `json:"total_baseline_tokens"`
	TotalOptimizedTokens int            `json:"total_optimized_tokens"`
	TotalTokensSaved     int            `json:"total_tokens_saved"`
	AvgReductionPercent  float64        `json:"avg_reduction_percent"`
	ByModel              map[string]int `json:"by_model"`
	ByProject            map[string]int `json:"by_project"`
	ByPlatform           map[string]int `json:"by_platform"`
}

var tokenSplitRe = regexp.MustCompile(`[A-Za-z0-9_]+|[^\sA-Za-z0-9_]`)

// EstimatePair uses the same counter for both texts. Chat framing and provider
// transformations are unknown, even when the local vocabulary matches.
func EstimatePair(model, base, optimized string) (int, int, string) {
	name := strings.ToLower(model)

	var codec tokenizer.Codec
	var err error
	if strings.HasPrefix(name, "gpt-4.1") || strings.HasPrefix(name, "gpt-5") {
		codec, err = tokenizer.Get(tokenizer.O200kBase)
	} else {
		codec, err = tokenizer.ForModel(tokenizer.Model(name))
	}
	if err == nil {
		a, e1 := codec.Count(base)
		b, e2 := codec.Count(optimized)
		if e1 == nil && e2 == nil {
			return a, b, codec.GetName()
		}
	}
	return heuristic(model, base), heuristic(model, optimized), "heuristic"
}

func EstimateTokens(model, text string) int {
	n, _, _ := EstimatePair(model, text, "")
	return n
}
func heuristic(model, text string) int {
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
	rec.SavingsBasis = "estimated_context"
	if rec.EstimatedBaselineIn > 0 && !rec.Bypassed {
		rec.TokensSaved = max(0, rec.EstimatedBaselineIn-rec.OptimizedIn)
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
			// Legacy records mixed provider counts and estimates.
			if rec.SavingsBasis == "" && rec.EstimatedBaselineIn > 0 && !rec.Bypassed {
				rec.TokensSaved = max(0, rec.EstimatedBaselineIn-rec.OptimizedIn)
				rec.ReductionPercent = math.Round(float64(rec.TokensSaved)*10000/float64(rec.EstimatedBaselineIn)) / 100
				rec.SavingsBasis = "estimated_context"
			}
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
		SavingsBasis: "estimated_context",
		ByModel:      make(map[string]int),
		ByProject:    make(map[string]int),
		ByPlatform:   make(map[string]int),
	}
	for _, r := range recs {
		sum.TotalRequests++
		sum.TotalBaselineTokens += r.EstimatedBaselineIn
		inTok := r.OptimizedIn
		if r.HasInput || r.ProviderReportedIn > 0 {
			sum.InputReports++
			sum.ProviderReportedIn += r.ProviderReportedIn
		}
		if r.HasOutput || r.OutputTokens > 0 {
			sum.OutputReports++
			sum.OutputTokens += r.OutputTokens
		}
		if !r.Bypassed {
			r.TokensSaved = max(0, r.EstimatedBaselineIn-inTok)
		}
		sum.TotalOptimizedTokens += inTok
		sum.TotalTokensSaved += r.TokensSaved
		if r.Model != "" {
			sum.ByModel[r.Model] += r.TokensSaved
		}
		if r.Project != "" {
			sum.ByProject[r.Project] += r.TokensSaved
		}
		if r.Environment != "" {
			sum.ByPlatform[r.Environment] += r.TokensSaved
		}
	}
	if sum.TotalBaselineTokens > 0 {
		sum.AvgReductionPercent = math.Round((float64(sum.TotalTokensSaved)/float64(sum.TotalBaselineTokens))*10000) / 100
	}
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
		"estimated_baseline_input_tokens", "estimated_optimized_input_tokens", "estimated_tokens_saved",
		"reduction_percent", "provider_reported_input_tokens", "provider_reported_output_tokens", "methods",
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
			reported(r.ProviderReportedIn, r.HasInput), reported(r.OutputTokens, r.HasOutput), strings.Join(r.OptimizationMethods, "|"),
		})
	}
	w.Flush()
	return sb.String(), w.Error()
}

func reported(n int, known bool) string {
	if !known && n == 0 {
		return ""
	}
	return fmt.Sprint(n)
}
