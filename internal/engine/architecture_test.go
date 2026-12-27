package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/analytics"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/selector"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/stub"
)

func TestArchitectureContext(t *testing.T) {
	repo := os.Getenv("OJAS_BENCH_REPO")
	if repo == "" {
		repo = "../.."
	}
	repo, err := filepath.Abs(repo)
	if err != nil {
		t.Fatal(err)
	}
	eng, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const query = "Explain the complete architecture of the OJAS-Layer repository, including its main modules, dependencies and request-processing flow."
	for _, q := range []string{query, "Describe the dependency graph and request flow"} {
		res, err := eng.Optimize(OptimizeRequest{RepoPath: repo, Query: q, Model: "gpt-4o"})
		if err != nil {
			t.Fatal(err)
		}
		if !res.Coverage.Architecture || len(res.Coverage.MissingDependencies) > 0 || len(res.SelectedFiles) <= 6 {
			t.Fatal(res.Coverage)
		}
		// Generate the ordered stage list from both sources, independently of
		// file ranking. A stub or a list of types cannot answer this task.
		stages := regexp.MustCompile(`(e\.IndexRepository|selector\.SelectRelevant|stub\.FoldFile|manifest\.BuildFromIndex)\(`)
		raw, err := os.ReadFile(filepath.Join(repo, "internal/engine/engine.go"))
		if err != nil {
			t.Fatal(err)
		}
		expected := stages.FindAllString(string(raw), -1)
		var actual []string
		for _, file := range res.FoldedFiles {
			if file.Path == "internal/engine/engine.go" {
				actual = stages.FindAllString(file.Content, -1)
			}
		}
		if len(expected) != 4 || !slices.Equal(expected, actual) {
			t.Fatalf("request flow %v, want %v", actual, expected)
		}
		// Check actual call sites, not contract names in the manifest.
		for file, call := range map[string]string{
			"internal/mcp/server.go":        "s.Engine.Optimize(",
			"internal/engine/engine.go":     "selector.SelectRelevant(",
			"internal/ast/indexer.go":       "filepath.WalkDir(",
			"internal/gateway/gateway.go":   "optimizeChatMessages(msgs)",
			"internal/selector/selector.go": "getGitModifiedFiles(",
		} {
			raw, err := os.ReadFile(filepath.Join(repo, file))
			if err != nil || !strings.Contains(string(raw), call) {
				t.Fatalf("baseline missing %s", call)
			}
			if !slices.ContainsFunc(res.FoldedFiles, func(i *stub.FoldedFile) bool {
				return i.Path == file && strings.Contains(i.Content, call) && len(i.KeptSymbols) > 0
			}) {
				t.Errorf("missing %s in %s", call, file)
			}
		}
		t.Logf("%s %d -> %d (%.2f%%) coverage %+v", res.Tokenizer, res.BaselineTokens, res.OptimizedTokens, res.ReductionPercent, res.Coverage)
		if old := os.Getenv("OJAS_BENCH_BEFORE"); old != "" && q == query {
			data, err := os.ReadFile(old)
			var prev OptimizeResult
			if err != nil || json.Unmarshal(data, &prev) != nil {
				t.Fatal("invalid baseline")
			}
			idx, _, err := eng.IndexRepository(repo)
			if err != nil {
				t.Fatal(err)
			}
			var files []string
			for _, f := range prev.FoldedFiles {
				files = append(files, f.Path)
			}
			t.Logf("previous context recounted %d, coverage %+v", analytics.EstimateTokens("gpt-4o", prev.OptimizedContext), selector.Measure(idx, q, files))
		}
	}
	capped, err := eng.Optimize(OptimizeRequest{RepoPath: repo, Query: query, MaxFiles: 1})
	if err != nil || len(capped.SelectedFiles) != 1 || len(capped.Coverage.MissingDependencies) == 0 {
		t.Fatal(capped, err)
	}
}
