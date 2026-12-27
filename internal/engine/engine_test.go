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

func TestSymbolMapImportClosureAndHonestDelta(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	_ = os.MkdirAll(filepath.Join(repo, "src", "utils"), 0755)
	_ = os.MkdirAll(filepath.Join(repo, "src", "services"), 0755)
	_ = os.WriteFile(filepath.Join(repo, "src", "utils", "validators.js"), []byte(
		"export function validateTask(t) { return Boolean(t.title); }\n"+
			"export function helperUnused() { return 42; }\n",
	), 0644)
	_ = os.WriteFile(filepath.Join(repo, "src", "services", "taskService.js"), []byte(
		"import { validateTask } from '../utils/validators.js';\n"+
			"export class TaskService {\n  create(t) { return validateTask(t); }\n}\n",
	), 0644)
	_ = os.WriteFile(filepath.Join(repo, "src", "services", "unrelated.js"), []byte(
		"export function billingSummary() { return 0; }\n",
	), 0644)

	eng, err := New(home)
	if err != nil {
		t.Fatal(err)
	}
	res, err := eng.Optimize(OptimizeRequest{
		RepoPath: repo,
		Query:    "Update TaskService create method",
		Model:    "gpt-4o",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Every indexed file must appear in the compact SYMBOL_MAP even if not selected verbatim.
	for _, want := range []string{"src/utils/validators.js", "src/services/taskService.js", "src/services/unrelated.js", "billingSummary"} {
		if !strings.Contains(res.Manifest, want) {
			t.Errorf("SYMBOL_MAP missing %q:\n%s", want, res.Manifest)
		}
	}
	// Direct 1-hop import (validators.js) must be pulled in automatically so no missing deps.
	if len(res.Coverage.MissingDependencies) != 0 {
		t.Errorf("expected no missing dependencies, got %v", res.Coverage.MissingDependencies)
	}

	// Tiny 1-file repo must honestly report negative RawDeltaTokens & IncreasedTokens=true.
	tiny := t.TempDir()
	_ = os.WriteFile(filepath.Join(tiny, "calc.go"), []byte("package calc\nfunc Add(a, b int) int { return a + b }\n"), 0644)
	tinyRes, err := eng.Optimize(OptimizeRequest{RepoPath: tiny, Query: "Fix Add", Model: "gpt-4o"})
	if err != nil {
		t.Fatal(err)
	}
	if tinyRes.RawDeltaTokens >= 0 || !tinyRes.IncreasedTokens || tinyRes.TokensSaved != 0 {
		t.Errorf("expected honest negative delta, got saved=%d raw_delta=%d increased=%v",
			tinyRes.TokensSaved, tinyRes.RawDeltaTokens, tinyRes.IncreasedTokens)
	}
}

func TestPersistentBaseDeltaManifest(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	fileA := filepath.Join(repo, "alpha.go")
	fileB := filepath.Join(repo, "beta.go")
	_ = os.WriteFile(fileA, []byte("package demo\nfunc AlphaOne() {}\n"), 0644)
	_ = os.WriteFile(fileB, []byte("package demo\nfunc BetaOne() {}\n"), 0644)

	eng, err := New(home)
	if err != nil {
		t.Fatal(err)
	}
	res1, err := eng.Optimize(OptimizeRequest{RepoPath: repo, Query: "Explain AlphaOne", Model: "gpt-4o"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res1.Manifest, "SYMBOL_MAP (all files):") || !strings.Contains(res1.Manifest, "BetaOne") {
		t.Fatalf("expected full SYMBOL_MAP on turn 1, got:\n%s", res1.Manifest)
	}

	// Modify only alpha.go; beta.go stays untouched.
	_ = os.WriteFile(fileA, []byte("package demo\nfunc AlphaOne() {}\nfunc AlphaTwo() {}\n"), 0644)
	res2, err := eng.Optimize(OptimizeRequest{RepoPath: repo, Query: "Check AlphaTwo", Model: "gpt-4o"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res2.Manifest, "DELTA[turn=2]") || !strings.Contains(res2.Manifest, "modified=[alpha.go]") {
		t.Fatalf("expected DELTA[turn=2] with modified=[alpha.go], got:\n%s", res2.Manifest)
	}
	if !strings.Contains(res2.Manifest, "AlphaTwo") || strings.Contains(res2.Manifest, "BetaOne") {
		t.Fatalf("expected SYMBOL_MAP_DELTA with only changed alpha.go symbols, got:\n%s", res2.Manifest)
	}
}
