package server

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/distiller"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/engine"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/gateway"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/onboard"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/security"
)

// RepoEntry tracks a connected local repository.
type RepoEntry struct {
	Path         string         `json:"path"`
	Name         string         `json:"name"`
	Status       string         `json:"status"`
	TotalFiles   int            `json:"total_files"`
	TotalSymbols int            `json:"total_symbols"`
	Languages    map[string]int `json:"languages"`
}

// AppServer serves the local REST API, Gateway, and Dashboard UI.
type AppServer struct {
	Engine  *engine.Engine
	Gateway *gateway.Gateway
	WebFS   embed.FS

	onboarding *onboard.Manager
	mu         sync.Mutex
	repos      map[string]RepoEntry
}

// New creates a configured AppServer.
func New(eng *engine.Engine, gw *gateway.Gateway, webFS embed.FS) *AppServer {
	manager, _ := onboard.New(eng.HomeDir)
	return &AppServer{
		onboarding: manager,
		Engine:     eng,
		Gateway:    gw,
		WebFS:      webFS,
		repos:      make(map[string]RepoEntry),
	}
}

// Handler returns the root HTTP mux.
func (s *AppServer) Handler() http.Handler {
	mux := http.NewServeMux()

	// Local AI Gateway
	mux.HandleFunc("/v1/chat/completions", s.Gateway.HandleOpenAIChat)
	mux.HandleFunc("/v1/messages", s.Gateway.HandleAnthropicMessages)

	// Dashboard & Integration REST API
	mux.HandleFunc("/api/health", s.handleHealth)
	mux.HandleFunc("/api/overview", s.handleOverview)
	mux.HandleFunc("/api/repos", s.handleRepos)
	mux.HandleFunc("/api/index", s.handleIndex)
	mux.HandleFunc("/api/optimize", s.handleOptimize)
	mux.HandleFunc("/api/distill", s.handleDistill)
	mux.HandleFunc("/api/retrieve", s.handleRetrieve)
	mux.HandleFunc("/api/analytics", s.handleAnalytics)
	mux.HandleFunc("/api/commands", s.handleCommands)
	mux.HandleFunc("/api/tasks", s.handleTasks)
	mux.HandleFunc("/api/filters", s.handleFilters)
	mux.HandleFunc("/api/history", s.handleHistory)
	mux.HandleFunc("/api/history/breakdown", s.handleHistoryBreakdown)
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("/api/export/csv", s.handleExportCSV)
	mux.HandleFunc("/api/providers", s.handleProviders)
	mux.HandleFunc("/api/security/clear", s.handleSecurityClear)

	// Embedded Dashboard UI
	sub, err := fs.Sub(s.WebFS, "web")
	if err == nil {
		mux.Handle("/", http.FileServer(http.FS(sub)))
	}

	dashboard := withCORS(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/integrations" {
			s.handleIntegrations(w, r)
			return
		}
		dashboard.ServeHTTP(w, r)
	})
}

func (s *AppServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "product": "OJAS-Layer", "version": "1.2.0"})
}

func (s *AppServer) handleOverview(w http.ResponseWriter, r *http.Request) {
	sum, _ := s.Engine.Analytics.Summarize()
	s.mu.Lock()
	repoCount := len(s.repos)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"summary":    sum,
		"repo_count": repoCount,
		"gateway":    "http://127.0.0.1:4242/v1/chat/completions",
	})
}

func (s *AppServer) handleRepos(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := make([]RepoEntry, 0, len(s.repos))
	for _, v := range s.repos {
		list = append(list, v)
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *AppServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RepoPath string `json:"repo_path"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.RepoPath == "" {
		http.Error(w, "repo_path is required", http.StatusBadRequest)
		return
	}
	idx, stats, err := s.Engine.IndexRepository(req.RepoPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	entry := RepoEntry{
		Path:         idx.RepoPath,
		Name:         filepath.Base(idx.RepoPath),
		Status:       idx.Status,
		TotalFiles:   stats.TotalFiles,
		TotalSymbols: stats.TotalSymbols,
		Languages:    idx.Languages,
	}
	s.mu.Lock()
	s.repos[idx.RepoPath] = entry
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{"repo": entry, "stats": stats})
}

func (s *AppServer) handleOptimize(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req engine.OptimizeRequest
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	res, err := s.Engine.Optimize(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *AppServer) handleDistill(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RawLog string `json:"raw_log"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, distiller.Distill(req.RawLog))
}

func (s *AppServer) handleRetrieve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RepoPath string `json:"repo_path"`
		File     string `json:"file"`
		Symbol   string `json:"symbol"`
		LogID    string `json:"log_id"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if req.LogID != "" {
		raw, err := s.Engine.RetrieveLog(req.LogID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"content": raw})
		return
	}
	src, err := s.Engine.RetrieveSymbol(req.RepoPath, req.File, req.Symbol)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"content": src})
}

func (s *AppServer) handleAnalytics(w http.ResponseWriter, r *http.Request) {
	sum, err := s.Engine.Analytics.Summarize()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *AppServer) handleHistory(w http.ResponseWriter, r *http.Request) {
	recs, err := s.Engine.Analytics.List()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, recs)
}

func (s *AppServer) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	csvData, err := s.Engine.Analytics.ExportCSV()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", "attachment; filename=ojas-analytics.csv")
	_, _ = w.Write([]byte(csvData))
}

func (s *AppServer) handleProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var req struct {
			Provider string `json:"provider"`
			APIKey   string `json:"api_key"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Provider == "" || req.APIKey == "" {
			http.Error(w, "provider and api_key required", http.StatusBadRequest)
			return
		}
		if err := security.StoreSecret("ojas-layer", strings.ToLower(req.Provider), req.APIKey); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "stored_in_os_keychain"})
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "GET or POST required", http.StatusMethodNotAllowed)
		return
	}

	providers := []string{"openai", "anthropic", "gemini", "deepseek", "ollama"}
	status := make([]map[string]any, 0, len(providers))
	for _, p := range providers {
		key, _ := security.LoadSecret("ojas-layer", p)
		status = append(status, map[string]any{
			"provider":   p,
			"configured": key != "",
		})
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *AppServer) handleSecurityClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Target string `json:"target"` // "history", "indexes", "all"
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if req.Target != "history" && req.Target != "indexes" && req.Target != "all" {
		http.Error(w, "target must be history, indexes, or all", http.StatusBadRequest)
		return
	}
	if req.Target == "history" || req.Target == "all" {
		_ = s.Engine.Analytics.Clear()
	}
	if req.Target == "indexes" || req.Target == "all" {
		_ = os.RemoveAll(filepath.Join(s.Engine.HomeDir, "indexes"))
		s.mu.Lock()
		s.repos = make(map[string]RepoEntry)
		s.mu.Unlock()
	}
	writeJSON(w, http.StatusOK, map[string]string{"cleared": req.Target})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func isLoopbackOrigin(origin string) bool {
	if origin == "" {
		return true
	}
	return origin == "http://127.0.0.1:4242" || origin == "http://localhost:4242" ||
		strings.HasPrefix(origin, "http://127.0.0.1:") || strings.HasPrefix(origin, "http://localhost:")
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			if !isLoopbackOrigin(origin) {
				http.Error(w, "cross-origin request blocked", http.StatusForbidden)
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		}
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-OJAS-Provider, X-OJAS-Bypass")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
