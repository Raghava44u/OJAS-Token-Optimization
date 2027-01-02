package manifest

import (
	"path/filepath"
	"strings"
	"testing"

	astindex "github.com/Raghava44u/OJAS-Token-Optimization/internal/ast"
)

func TestManifestBuildSaveLoadAndDeltaFolding(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "manifest.json")

	idx1 := &astindex.RepoIndex{
		RepoPath:  "/repo",
		Languages: map[string]int{"go": 2},
		Files: map[string]*astindex.FileIndex{
			"a.go": {Path: "a.go", SHA256: "h1", Symbols: []astindex.Symbol{{Name: "Alpha", Kind: astindex.KindFunction, Exported: true}}},
			"b.go": {Path: "b.go", SHA256: "h2", Symbols: []astindex.Symbol{{Name: "Beta", Kind: astindex.KindType, Exported: true}}},
		},
	}

	m1 := BuildFromIndex(idx1, nil, "Turn 1 task", nil)
	if err := Save(path, m1); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	r1 := loaded.RenderCompact()
	if !strings.Contains(r1, "SYMBOL_MAP (all files):") || !strings.Contains(r1, "Alpha") || !strings.Contains(r1, "Beta") {
		t.Fatalf("Turn 1 compact render missing symbol map:\n%s", r1)
	}

	// Modify a.go, delete b.go, add c.go and advance 4 turns to verify delta folding & monotonic turn IDs.
	idx2 := &astindex.RepoIndex{
		RepoPath:  "/repo",
		Languages: map[string]int{"go": 2},
		Files: map[string]*astindex.FileIndex{
			"a.go": {Path: "a.go", SHA256: "h1_new", Symbols: []astindex.Symbol{{Name: "AlphaV2", Kind: astindex.KindFunction, Exported: true}}},
			"c.go": {Path: "c.go", SHA256: "h3", Symbols: []astindex.Symbol{{Name: "Gamma", Kind: astindex.KindFunction, Exported: true}}},
		},
	}
	m := BuildFromIndex(idx2, loaded, "Turn 2 edit", nil)
	r2 := m.RenderCompact()
	if !strings.Contains(r2, "DELTA[turn=2]") || !strings.Contains(r2, "SYMBOL_MAP_DELTA") || !strings.Contains(r2, "AlphaV2") {
		t.Fatalf("expected Turn 2 delta render with AlphaV2, got:\n%s", r2)
	}
	for i := 0; i < 3; i++ {
		m = BuildFromIndex(idx2, m, "Follow-up", nil)
	}
	if len(m.Deltas) != 3 {
		t.Fatalf("expected deltas capped at 3, got %d", len(m.Deltas))
	}
	if m.Deltas[len(m.Deltas)-1].Turn != 5 {
		t.Fatalf("expected monotonic Turn=5, got %d", m.Deltas[len(m.Deltas)-1].Turn)
	}
	r5 := m.RenderCompact()
	if !strings.Contains(r5, "DELTA[turn=5]") || strings.Contains(r5, "SYMBOL_MAP (all files):") {
		t.Fatalf("expected compact unchanged Turn 5 delta, got:\n%s", r5)
	}
}
