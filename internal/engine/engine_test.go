package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEngineOptimizeAndRetrieve(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()

	// Create a multi-file repo with unrelated functions + target function
	_ = os.MkdirAll(filepath.Join(repo, "src"), 0755)
	_ = os.WriteFile(filepath.Join(repo, "src", "ui.ts"), []byte(strings.Repeat("export function renderButton() { return '<button>Buy</button>'; }\n", 20)), 0644)
	_ = os.WriteFile(filepath.Join(repo, "src", "checkout.ts"), []byte(
		"export interface Coupon { code: string; value: number; }\n"+
			"export function getCart() { return { id: '1' }; }\n"+
			"export function validateStock() { return true; }\n"+
			"export function applyCoupon(price: number, pct: number) {\n"+
			"  return price * (1 - pct / 100);\n"+
			"}\n",
	), 0644)

	eng, err := New(home)
	if err != nil {
		t.Fatalf("engine.New failed: %v", err)
	}

	res, err := eng.Optimize(OptimizeRequest{
		RepoPath: repo,
		Query:    "Fix applyCoupon to return integer cents",
		RawLog:   "[pretest] ok\n✖ applyCoupon fails at src/checkout.ts:4\nAssertionError: 1499.5 !== 1499\n",
		History:  []string{"turn1", "turn2", "turn3", "turn4"},
		Model:    "gpt-4o",
	})
	if err != nil {
		t.Fatalf("Optimize failed: %v", err)
	}
	if res.TokensSaved <= 0 || res.ReductionPercent <= 0 {
		t.Fatalf("expected positive token savings, got %+v", res)
	}
	if !strings.Contains(res.OptimizedContext, "applyCoupon") {
		t.Fatalf("expected applyCoupon in optimized context")
	}

	// On-demand retrieval of omitted symbol
	src, err := eng.RetrieveSymbol(repo, "src/checkout.ts", "validateStock")
	if err != nil || !strings.Contains(src, "validateStock") {
		t.Fatalf("on-demand symbol retrieval failed: %v %q", err, src)
	}
}
