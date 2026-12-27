package astindex

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIndexRepoAndIncremental(t *testing.T) {
	dir := t.TempDir()
	goFile := filepath.Join(dir, "main.go")
	tsFile := filepath.Join(dir, "checkout.ts")
	pyFile := filepath.Join(dir, "tax.py")

	_ = os.WriteFile(goFile, []byte("package main\nimport \"fmt\"\nfunc hello() { fmt.Println(\"hi\") }\n"), 0644)
	_ = os.WriteFile(tsFile, []byte("import { Item } from './types';\nexport function applyCoupon(x: number) { return Math.floor(x * 0.5); }\nexport function helper() { return 1; }\n"), 0644)
	_ = os.WriteFile(pyFile, []byte("import math\ndef calc_tax(x):\n    return round(x * 0.08)\n"), 0644)

	idx, stats, err := IndexRepo(dir, nil)
	if err != nil {
		t.Fatalf("IndexRepo failed: %v", err)
	}
	if stats.TotalFiles != 3 || stats.ParsedFiles != 3 {
		t.Fatalf("expected 3 parsed files, got %+v", stats)
	}
	if idx.Languages["go"] != 1 || idx.Languages["typescript"] != 1 || idx.Languages["python"] != 1 {
		t.Fatalf("unexpected language counts: %+v", idx.Languages)
	}

	// Incremental run with no changes should skip all 3 files
	idx2, stats2, err := IndexRepo(dir, idx)
	if err != nil {
		t.Fatalf("incremental IndexRepo failed: %v", err)
	}
	if stats2.SkippedFiles != 3 || stats2.ParsedFiles != 0 {
		t.Fatalf("expected 3 skipped files, got %+v", stats2)
	}

	// Modify 1 file and delete 1 file
	_ = os.WriteFile(tsFile, []byte("export function applyCoupon(x: number) { return Math.floor(x * 0.5); }\n"), 0644)
	_ = os.Remove(pyFile)
	_, stats3, err := IndexRepo(dir, idx2)
	if err != nil {
		t.Fatalf("incremental update failed: %v", err)
	}
	if stats3.ParsedFiles != 1 || stats3.DeletedFiles != 1 {
		t.Fatalf("expected 1 parsed and 1 deleted, got %+v", stats3)
	}
}
