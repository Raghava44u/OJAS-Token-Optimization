package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/analytics"
	astindex "github.com/Raghava44u/OJAS-Token-Optimization/internal/ast"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/distiller"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/manifest"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/retrieval"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/security"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/selector"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/stub"
)

// OptimizeRequest describes a task-level context optimization request.
type OptimizeRequest struct {
	RepoPath    string   `json:"repo_path"`
	Query       string   `json:"query"`
	RawLog      string   `json:"raw_log,omitempty"`
	History     []string `json:"history,omitempty"`
	Model       string   `json:"model,omitempty"`
	Provider    string   `json:"provider,omitempty"`
	Environment string   `json:"environment,omitempty"`
	MaxFiles    int      `json:"max_files,omitempty"`
}

// OptimizeResult contains the optimized prompt payload, retained/omitted breakdown, and metrics.
type OptimizeResult struct {
	Coverage         selector.Coverage    `json:"coverage"`
	SavingsBasis     string               `json:"savings_basis"`
	Tokenizer        string               `json:"tokenizer"`
	OptimizedContext string               `json:"optimized_context"`
	Manifest         string               `json:"manifest"`
	DistilledLog     string               `json:"distilled_log,omitempty"`
	SelectedFiles    []selector.FileScore `json:"selected_files"`
	FoldedFiles      []*stub.FoldedFile   `json:"folded_files"`
	BaselineTokens   int                  `json:"baseline_tokens"`
	OptimizedTokens  int                  `json:"optimized_tokens"`
	TokensSaved      int                  `json:"tokens_saved"`
	RawDeltaTokens   int                  `json:"raw_delta_tokens"`
	IncreasedTokens  bool                 `json:"increased_tokens,omitempty"`
	ReductionPercent float64              `json:"reduction_percent"`
	SummaryBanner    string               `json:"summary_banner,omitempty"`
	OverheadMs       float64              `json:"overhead_ms"`
	AppliedMethods   []string             `json:"applied_methods"`
}

// Engine coordinates local indexing, optimization, retrieval, and analytics.
type Engine struct {
	HomeDir   string
	Analytics *analytics.Store
}

// New creates an Engine rooted at ~/.ojas (or custom homeDir).
func New(homeDir string) (*Engine, error) {
	if homeDir == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		homeDir = filepath.Join(h, ".ojas")
	}
	store, err := analytics.NewStore(filepath.Join(homeDir, "analytics.jsonl"))
	if err != nil {
		return nil, err
	}
	return &Engine{HomeDir: homeDir, Analytics: store}, nil
}

func (e *Engine) indexPathFor(repoPath string) string {
	abs, _ := filepath.Abs(repoPath)
	safe := strings.NewReplacer("/", "_", "\\", "_", ":", "_").Replace(abs)
	return filepath.Join(e.HomeDir, "indexes", safe+".json")
}

func (e *Engine) manifestPathFor(repoPath string) string {
	abs, _ := filepath.Abs(repoPath)
	safe := strings.NewReplacer("/", "_", "\\", "_", ":", "_").Replace(abs)
	return filepath.Join(e.HomeDir, "manifests", safe+".json")
}

// IndexRepository runs initial or incremental AST indexing and persists the index locally.
func (e *Engine) IndexRepository(repoPath string) (*astindex.RepoIndex, *astindex.IndexStats, error) {
	idxPath := e.indexPathFor(repoPath)
	existing, _ := astindex.LoadIndex(idxPath)
	idx, stats, err := astindex.IndexRepo(repoPath, existing)
	if idx != nil {
		_ = astindex.SaveIndex(idxPath, idx)
	}
	return idx, stats, err
}

// Optimize executes the full Context Firewall pipeline locally.
func (e *Engine) Optimize(req OptimizeRequest) (*OptimizeResult, error) {
	t0 := time.Now()
	idx, _, err := e.IndexRepository(req.RepoPath)
	if err != nil {
		return nil, err
	}

	var methods []string
	var baselineRaw strings.Builder
	baselineRaw.WriteString(req.Query)
	baselineRaw.WriteString("\n")
	for _, h := range req.History {
		baselineRaw.WriteString(h)
		baselineRaw.WriteString("\n")
	}
	baselineRaw.WriteString(req.RawLog)
	baselineRaw.WriteString("\n")

	// Include full repo source in baseline estimate (up to all indexed files)
	var paths []string
	for rel := range idx.Files {
		paths = append(paths, rel)
	}
	sort.Strings(paths)
	for _, rel := range paths {
		if p, err := security.SafeJoin(req.RepoPath, rel); err == nil {
			if b, err := os.ReadFile(p); err == nil {
				baselineRaw.Write(b)
				baselineRaw.WriteString("\n")
			}
		}
	}

	// 1. Log Distiller
	var distilledLog string
	var errRefs []string
	var logPointer string
	if strings.TrimSpace(req.RawLog) != "" {
		dr := distiller.Distill(req.RawLog)
		distilledLog = security.RedactSecrets(dr.Distilled)
		errRefs = dr.FileRefs
		methods = append(methods, "log_distiller")

		// Persist raw log locally for on-demand retrieval
		logsDir := filepath.Join(e.HomeDir, "logs")
		_ = os.MkdirAll(logsDir, 0755)
		logID := fmt.Sprintf("log_%d", time.Now().UnixNano())
		_ = os.WriteFile(filepath.Join(logsDir, logID+".log"), []byte(security.RedactSecrets(req.RawLog)), 0600)
		logPointer = logID
	}

	// 2. Relevant Context Selection
	selected := selector.SelectRelevant(idx, selector.SelectionRequest{
		Query:        req.Query,
		ErrorRefs:    errRefs,
		MaxFiles:     req.MaxFiles,
		IncludeTests: true,
	})
	methods = append(methods, "relevant_selector")

	// 3. AST / Stub Folder
	var folded []*stub.FoldedFile
	var included []string
	var foldedBuilder strings.Builder
	for _, sc := range selected {
		keep := make(map[string]bool)
		for _, sym := range sc.RelevantSymbols {
			keep[sym] = true
		}
		ff, err := stub.FoldFile(req.RepoPath, sc.Path, idx.Files[sc.Path], keep, true)
		if err == nil {
			included = append(included, sc.Path)
			folded = append(folded, ff)
			foldedBuilder.WriteString(ff.Content)
			foldedBuilder.WriteString("\n")
		}
	}
	methods = append(methods, "ast_stub_folder")

	// 4. Base + Delta Manifest (persistent across turns)
	manifestPath := e.manifestPathFor(req.RepoPath)
	prevManifest, _ := manifest.Load(manifestPath)
	m := manifest.BuildFromIndex(idx, prevManifest, fmt.Sprintf("Task: %s (history turns=%d folded)", security.RedactSecrets(req.Query), len(req.History)), errRefs)
	if logPointer != "" {
		m.AddPointer("log", logPointer+".log", req.RawLog)
	}
	_ = manifest.Save(manifestPath, m)
	manifestStr := m.RenderCompact()
	methods = append(methods, "base_delta_manifest")

	var optBuilder strings.Builder
	optBuilder.WriteString("=== OJAS CONTEXT MANIFEST ===\n")
	optBuilder.WriteString(manifestStr)
	if distilledLog != "" {
		optBuilder.WriteString("\n=== DISTILLED LOG ===\n")
		optBuilder.WriteString(distilledLog)
		optBuilder.WriteString("\n")
	}
	optBuilder.WriteString("\n=== FOLDED CODE ===\n")
	optBuilder.WriteString(foldedBuilder.String())
	// The delta already contains the task.

	optimizedCtx := optBuilder.String()
	coverage := selector.Measure(idx, req.Query, included)
	baseTok, optTok, counter := analytics.EstimatePair(req.Model, baselineRaw.String(), optimizedCtx)
	rawDelta := baseTok - optTok
	saved := max(0, rawDelta)
	pct := 0.0
	if baseTok > 0 {
		pct = float64(int((float64(saved)/float64(baseTok))*10000)) / 100.0
	}
	overheadMs := float64(time.Since(t0).Microseconds()) / 1000.0

	_ = e.Analytics.Record(analytics.RequestRecord{
		RequestID:           fmt.Sprintf("req_%d", time.Now().UnixNano()),
		Timestamp:           time.Now().UTC(),
		Project:             filepath.Base(req.RepoPath),
		Environment:         req.Environment,
		Provider:            req.Provider,
		Model:               req.Model,
		EstimatedBaselineIn: baseTok,
		OptimizedIn:         optTok,
		TokensSaved:         saved,
		ReductionPercent:    pct,
		OptimizationMethods: methods,
		OptimizationMs:      overheadMs,
	})

	return &OptimizeResult{
		Coverage: coverage, SavingsBasis: "estimated_context", Tokenizer: counter,
		OptimizedContext: optimizedCtx,
		Manifest:         manifestStr,
		DistilledLog:     distilledLog,
		SelectedFiles:    selected,
		FoldedFiles:      folded,
		BaselineTokens:   baseTok,
		OptimizedTokens:  optTok,
		TokensSaved:      saved,
		RawDeltaTokens:   rawDelta,
		IncreasedTokens:  rawDelta < 0,
		ReductionPercent: pct,
		SummaryBanner:    e.FormatSummaryBanner(baseTok, optTok, saved, pct),
		OverheadMs:       overheadMs,
		AppliedMethods:   methods,
	}, nil
}

// RetrieveSymbol fetches a full original symbol implementation on-demand.
func (e *Engine) RetrieveSymbol(repoPath, relPath, symbolName string) (string, error) {
	idx, _ := astindex.LoadIndex(e.indexPathFor(repoPath))
	return retrieval.RetrieveSymbol(repoPath, idx, relPath, symbolName)
}

// RetrieveLog fetches a full original raw log artifact on-demand.
func (e *Engine) RetrieveLog(logID string) (string, error) {
	return retrieval.RetrieveLog(filepath.Join(e.HomeDir, "logs"), logID)
}
