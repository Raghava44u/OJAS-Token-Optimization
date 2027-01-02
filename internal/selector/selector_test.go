package selector

import (
	"testing"

	astindex "github.com/Raghava44u/OJAS-Token-Optimization/internal/ast"
)

func TestSelectRelevantRankingAndImportClosure(t *testing.T) {
	idx := &astindex.RepoIndex{
		RepoPath: "/repo",
		Files: map[string]*astindex.FileIndex{
			"src/services/order.js": {
				Path:    "src/services/order.js",
				Imports: []string{"../utils/validate.js"},
				Symbols: []astindex.Symbol{{Name: "createOrder", Kind: astindex.KindFunction, Calls: []string{"isValidOrder"}}},
			},
			"src/utils/validate.js": {
				Path:    "src/utils/validate.js",
				Symbols: []astindex.Symbol{{Name: "isValidOrder", Kind: astindex.KindFunction}},
			},
			"src/unrelated/theme.js": {
				Path:    "src/unrelated/theme.js",
				Symbols: []astindex.Symbol{{Name: "renderTheme", Kind: astindex.KindFunction}},
			},
		},
	}

	selected := SelectRelevant(idx, SelectionRequest{Query: "fix createOrder bug"})
	if len(selected) < 2 {
		t.Fatalf("expected order.js + imported validate.js, got %+v", selected)
	}
	var included []string
	for _, s := range selected {
		included = append(included, s.Path)
	}
	cov := Measure(idx, "fix createOrder bug", included)
	if len(cov.MissingDependencies) != 0 {
		t.Fatalf("expected zero missing dependencies, got %+v", cov.MissingDependencies)
	}
}
