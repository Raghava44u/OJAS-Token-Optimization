package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/cmdopt"
)

// LocalSettings holds user preferences stored in ~/.ojas/settings.json without modifying host editors.
type LocalSettings struct {
	RepoOptimization        bool   `json:"repo_optimization"`
	CommandOptimization     bool   `json:"command_optimization"`
	ConservativeCompression bool   `json:"conservative_compression"`
	RawOutputRetention      bool   `json:"raw_output_retention"`
	AnalyticsEnabled        bool   `json:"analytics_enabled"`
	BypassRules             string `json:"bypass_rules"`
}

func defaultSettings() LocalSettings {
	return LocalSettings{
		RepoOptimization:        true,
		CommandOptimization:     true,
		ConservativeCompression: true,
		RawOutputRetention:      false,
		AnalyticsEnabled:        true,
		BypassRules:             "--json, --porcelain, --verbose",
	}
}

func (s *AppServer) handleCommands(w http.ResponseWriter, r *http.Request) {
	sum, err := s.Engine.Analytics.SummarizeCommands()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *AppServer) handleTasks(w http.ResponseWriter, r *http.Request) {
	sum, err := s.Engine.Analytics.SummarizeTasks()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *AppServer) handleFilters(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, cmdopt.BuiltInFilters())
}

func (s *AppServer) handleHistoryBreakdown(w http.ResponseWriter, r *http.Request) {
	hb, err := s.Engine.Analytics.SummarizeHistory()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, hb)
}

func (s *AppServer) handleSettings(w http.ResponseWriter, r *http.Request) {
	path := filepath.Join(s.Engine.HomeDir, "settings.json")
	if r.Method == http.MethodGet {
		b, err := os.ReadFile(path)
		if err != nil {
			writeJSON(w, http.StatusOK, defaultSettings())
			return
		}
		var cfg LocalSettings
		if json.Unmarshal(b, &cfg) != nil {
			writeJSON(w, http.StatusOK, defaultSettings())
			return
		}
		writeJSON(w, http.StatusOK, cfg)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "GET or POST required", http.StatusMethodNotAllowed)
		return
	}
	var cfg LocalSettings
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON"})
		return
	}
	_ = os.MkdirAll(s.Engine.HomeDir, 0755)
	b, _ := json.MarshalIndent(cfg, "", "  ")
	if err := os.WriteFile(path, b, 0600); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}
