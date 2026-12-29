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
	Category            string    `json:"category,omitempty"`
	CommandName         string    `json:"command_name,omitempty"`
	FilterUsed          string    `json:"filter_used,omitempty"`
	RawBytes            int       `json:"raw_bytes,omitempty"`
	OptimizedBytes      int       `json:"optimized_bytes,omitempty"`
	FilterFailed        bool      `json:"filter_failed,omitempty"`
	FallbackUsed        bool      `json:"fallback_used,omitempty"`
	RecoveryRequested   bool      `json:"recovery_requested,omitempty"`
	TaskID              string    `json:"task_id,omitempty"`
	SessionID           string    `json:"session_id,omitempty"`
	ModelCalls          int       `json:"model_calls,omitempty"`
	ToolCalls           int       `json:"tool_calls,omitempty"`
	RepeatedTools       int       `json:"repeated_tools,omitempty"`
	FailedOps           int       `json:"failed_ops,omitempty"`
	IncreasedTokens     bool      `json:"increased_tokens,omitempty"`
}

// CommandStat aggregates metrics for a single command or category.
type CommandStat struct {
	Command          string  `json:"command"`
	FilterUsed       string  `json:"filter_used"`
	Processed        int     `json:"processed"`
	Optimized        int     `json:"optimized"`
	Bypassed         int     `json:"bypassed"`
	FilterFailures   int     `json:"filter_failures"`
	Fallbacks        int     `json:"fallbacks"`
	Recoveries       int     `json:"recoveries"`
	RawBytes         int     `json:"raw_bytes"`
	OptimizedBytes   int     `json:"optimized_bytes"`
	OriginalTokens   int     `json:"original_tokens"`
	OptimizedTokens  int     `json:"optimized_tokens"`
	TokensSaved      int     `json:"tokens_saved"`
	ReductionPercent float64 `json:"reduction_percent"`
	AvgLatencyMs     float64 `json:"avg_latency_ms"`
}

// CommandSummary aggregates all command-level optimization metrics.
type CommandSummary struct {
	TotalProcessed  int           `json:"total_processed"`
	TotalOptimized  int           `json:"total_optimized"`
	TotalBypassed   int           `json:"total_bypassed"`
	FilterFailures  int           `json:"filter_failures"`
	FallbackCount   int           `json:"fallback_count"`
	RecoveryCount   int           `json:"recovery_count"`
	OriginalTokens  int           `json:"original_tokens"`
	OptimizedTokens int           `json:"optimized_tokens"`
	TokensSaved     int           `json:"tokens_saved"`
	AvgReductionPct float64       `json:"avg_reduction_percent"`
	AvgLatencyMs    float64       `json:"avg_latency_ms"`
	Commands        []CommandStat `json:"commands"`
}

// TaskDiagnostic highlights workflows where aggressive compression or retries increased cost.
type TaskDiagnostic struct {
	TaskID               string   `json:"task_id"`
	ModelCalls           int      `json:"model_calls"`
	ToolCalls            int      `json:"tool_calls"`
	RepeatedTools        int      `json:"repeated_tools"`
	FailedOps            int      `json:"failed_ops"`
	AdditionalRetrievals int      `json:"additional_retrievals"`
	EstimatedSaved       int      `json:"estimated_saved"`
	ProviderReportedIn   int      `json:"provider_reported_input_tokens"`
	IncreasedConsumption bool     `json:"increased_consumption"`
	Warnings             []string `json:"warnings,omitempty"`
}

// TaskSummary aggregates workflow-level metrics and retry/regression diagnostics.
type TaskSummary struct {
	TotalTasks          int              `json:"total_tasks"`
	TotalModelCalls     int              `json:"total_model_calls"`
	TotalToolCalls      int              `json:"total_tool_calls"`
	TotalRepeatedTools  int              `json:"total_repeated_tools"`
	TotalFailedOps      int              `json:"total_failed_ops"`
	TotalRetrievals     int              `json:"total_retrievals"`
	RegressionCount     int              `json:"regression_count"`
	Tasks               []TaskDiagnostic `json:"tasks"`
	Recommendations     []string         `json:"recommendations"`
}

// HistoryBreakdown provides daily, weekly, monthly, and entity-level groupings.
type HistoryBreakdown struct {
	Daily     map[string]int `json:"daily"`
	Weekly    map[string]int `json:"weekly"`
	Monthly   map[string]int `json:"monthly"`
	ByRepo    map[string]int `json:"by_repo"`
	BySession map[string]int `json:"by_session"`
	ByCommand map[string]int `json:"by_command"`
	ByTask    map[string]int `json:"by_task"`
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

// SummarizeCommands aggregates command-level optimization metrics.
func (s *Store) SummarizeCommands() (CommandSummary, error) {
	recs, err := s.List()
	if err != nil {
		return CommandSummary{}, err
	}
	byCmd := map[string]*CommandStat{}
	latSum := map[string]float64{}
	var totalLat float64
	out := CommandSummary{}
	for _, r := range recs {
		if r.Category != "command" && r.CommandName == "" {
			continue
		}
		name := r.CommandName
		if name == "" {
			name = "unknown"
		}
		st, ok := byCmd[name]
		if !ok {
			st = &CommandStat{Command: name, FilterUsed: r.FilterUsed}
			byCmd[name] = st
		}
		st.Processed++
		out.TotalProcessed++
		if r.Bypassed {
			st.Bypassed++
			out.TotalBypassed++
		} else {
			st.Optimized++
			out.TotalOptimized++
		}
		if r.FilterFailed {
			st.FilterFailures++
			out.FilterFailures++
		}
		if r.FallbackUsed {
			st.Fallbacks++
			out.FallbackCount++
		}
		if r.RecoveryRequested {
			st.Recoveries++
			out.RecoveryCount++
		}
		st.RawBytes += r.RawBytes
		st.OptimizedBytes += r.OptimizedBytes
		st.OriginalTokens += r.EstimatedBaselineIn
		st.OptimizedTokens += r.OptimizedIn
		saved := max(0, r.EstimatedBaselineIn-r.OptimizedIn)
		if !r.Bypassed {
			st.TokensSaved += saved
			out.TokensSaved += saved
		}
		out.OriginalTokens += r.EstimatedBaselineIn
		out.OptimizedTokens += r.OptimizedIn
		latSum[name] += r.OptimizationMs
		totalLat += r.OptimizationMs
	}
	for name, st := range byCmd {
		if st.OriginalTokens > 0 {
			st.ReductionPercent = math.Round((float64(st.TokensSaved)/float64(st.OriginalTokens))*10000) / 100
		}
		if st.Processed > 0 {
			st.AvgLatencyMs = math.Round((latSum[name]/float64(st.Processed))*100) / 100
		}
		out.Commands = append(out.Commands, *st)
	}
	if out.OriginalTokens > 0 {
		out.AvgReductionPct = math.Round((float64(out.TokensSaved)/float64(out.OriginalTokens))*10000) / 100
	}
	if out.TotalProcessed > 0 {
		out.AvgLatencyMs = math.Round((totalLat/float64(out.TotalProcessed))*100) / 100
	}
	return out, nil
}

// SummarizeTasks evaluates task-level consumption and detects retry/compression regressions.
func (s *Store) SummarizeTasks() (TaskSummary, error) {
	recs, err := s.List()
	if err != nil {
		return TaskSummary{}, err
	}
	byTask := map[string]*TaskDiagnostic{}
	out := TaskSummary{}
	for _, r := range recs {
		tid := r.TaskID
		if tid == "" {
			tid = r.SessionID
		}
		if tid == "" {
			continue
		}
		td, ok := byTask[tid]
		if !ok {
			td = &TaskDiagnostic{TaskID: tid}
			byTask[tid] = td
		}
		td.ModelCalls += r.ModelCalls
		td.ToolCalls += r.ToolCalls
		td.RepeatedTools += r.RepeatedTools
		td.FailedOps += r.FailedOps
		td.AdditionalRetrievals += r.RetrievalCount
		td.EstimatedSaved += max(0, r.EstimatedBaselineIn-r.OptimizedIn)
		td.ProviderReportedIn += r.ProviderReportedIn
		if r.IncreasedTokens {
			td.IncreasedConsumption = true
		}
	}
	for _, td := range byTask {
		if td.RepeatedTools > 0 {
			td.Warnings = append(td.Warnings, "repeated tool calls detected; verify context completeness")
		}
		if td.FailedOps > 0 && td.AdditionalRetrievals > 0 {
			td.Warnings = append(td.Warnings, "failed operation followed by extra retrieval; consider conservative compression")
		}
		if td.IncreasedConsumption {
			out.RegressionCount++
			td.Warnings = append(td.Warnings, "net token consumption increased on this task")
		}
		out.TotalTasks++
		out.TotalModelCalls += td.ModelCalls
		out.TotalToolCalls += td.ToolCalls
		out.TotalRepeatedTools += td.RepeatedTools
		out.TotalFailedOps += td.FailedOps
		out.TotalRetrievals += td.AdditionalRetrievals
		out.Tasks = append(out.Tasks, *td)
	}
	if out.RegressionCount > 0 {
		out.Recommendations = append(out.Recommendations, "Enable conservative compression or raw-output recovery for failing test/build commands to prevent retry loops.")
	}
	if out.TotalRepeatedTools > 0 {
		out.Recommendations = append(out.Recommendations, "Preserve dependency closures and error context to minimize repeated tool invocations.")
	}
	return out, nil
}

// SummarizeHistory groups token savings across time periods and dimensions.
func (s *Store) SummarizeHistory() (HistoryBreakdown, error) {
	recs, err := s.List()
	if err != nil {
		return HistoryBreakdown{}, err
	}
	hb := HistoryBreakdown{
		Daily:     map[string]int{},
		Weekly:    map[string]int{},
		Monthly:   map[string]int{},
		ByRepo:    map[string]int{},
		BySession: map[string]int{},
		ByCommand: map[string]int{},
		ByTask:    map[string]int{},
	}
	for _, r := range recs {
		saved := max(0, r.EstimatedBaselineIn-r.OptimizedIn)
		if r.Bypassed {
			saved = 0
		}
		if !r.Timestamp.IsZero() {
			hb.Daily[r.Timestamp.Format("2006-01-02")] += saved
			yr, wk := r.Timestamp.ISOWeek()
			hb.Weekly[fmt.Sprintf("%04d-W%02d", yr, wk)] += saved
			hb.Monthly[r.Timestamp.Format("2006-01")] += saved
		}
		if r.Project != "" {
			hb.ByRepo[r.Project] += saved
		}
		if r.SessionID != "" {
			hb.BySession[r.SessionID] += saved
		}
		if r.CommandName != "" {
			hb.ByCommand[r.CommandName] += saved
		}
		if r.TaskID != "" {
			hb.ByTask[r.TaskID] += saved
		}
	}
	return hb, nil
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
