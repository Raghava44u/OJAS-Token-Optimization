package retrieval

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	astindex "github.com/Raghava44u/OJAS-Token-Optimization/internal/ast"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/security"
)

func TestRetrieveSymbolAndLogSecurity(t *testing.T) {
	repo := t.TempDir()
	srcPath := filepath.Join(repo, "app.go")
	src := "package app\n\nfunc Hello() string {\n\treturn \"sk-proj-1234567890abcdefghijklmnop\"\n}\n\nfunc Other() {}\n"
	if err := os.WriteFile(srcPath, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	idx := &astindex.RepoIndex{
		RepoPath: repo,
		Files: map[string]*astindex.FileIndex{
			"app.go": {
				Path: "app.go",
				Symbols: []astindex.Symbol{
					{Name: "Hello", ID: "app.go::Hello", StartLine: 3, EndLine: 5},
					{Name: "Other", ID: "app.go::Other", StartLine: 7, EndLine: 7},
				},
			},
		},
	}

	got, err := RetrieveSymbol(repo, idx, "app.go", "Hello")
	if err != nil {
		t.Fatalf("RetrieveSymbol failed: %v", err)
	}
	if !strings.Contains(got, "func Hello()") || strings.Contains(got, "func Other()") {
		t.Fatalf("unexpected slice: %q", got)
	}
	if strings.Contains(got, "sk-proj-") || !strings.Contains(got, "[REDACTED_SECRET]") {
		t.Fatalf("expected secret redaction, got %q", got)
	}

	if _, err := RetrieveSymbol(repo, idx, "../../etc/passwd", "Hello"); !errors.Is(err, security.ErrPathTraversal) {
		t.Fatalf("expected ErrPathTraversal, got %v", err)
	}

	logsDir := filepath.Join(repo, "logs")
	_ = os.MkdirAll(logsDir, 0755)
	_ = os.WriteFile(filepath.Join(logsDir, "run1.log"), []byte("ERROR token=ghp_1234567890abcdefghij1234"), 0600)
	logText, err := RetrieveLog(logsDir, "run1")
	if err != nil {
		t.Fatalf("RetrieveLog failed: %v", err)
	}
	if strings.Contains(logText, "ghp_") || !strings.Contains(logText, "[REDACTED_SECRET]") {
		t.Fatalf("expected redacted log, got %q", logText)
	}
}
