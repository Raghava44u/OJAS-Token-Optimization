package stub

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	astindex "github.com/Raghava44u/OJAS-Token-Optimization/internal/ast"
)

func TestFoldFileKeepsRelevantAndStubsUnrelated(t *testing.T) {
	repo := t.TempDir()
	src := "package demo\n\ntype Config struct{ Name string }\n\nfunc Important() {\n\tprintln(\"sk-proj-1234567890abcdefghijklmnop\")\n}\n\nfunc Unrelated() {\n\tprintln(\"noise\")\n}\n"
	if err := os.WriteFile(filepath.Join(repo, "demo.go"), []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	fi := &astindex.FileIndex{
		Path:      "demo.go",
		Language:  "go",
		LineCount: 11,
		Symbols: []astindex.Symbol{
			{Name: "Config", Kind: astindex.KindStruct, StartLine: 3, EndLine: 3, Signature: "type Config struct"},
			{Name: "Important", Kind: astindex.KindFunction, StartLine: 5, EndLine: 7, Signature: "func Important()"},
			{Name: "Unrelated", Kind: astindex.KindFunction, StartLine: 9, EndLine: 11, Signature: "func Unrelated()"},
		},
	}

	ff, err := FoldFile(repo, "demo.go", fi, map[string]bool{"Important": true}, true)
	if err != nil {
		t.Fatalf("FoldFile failed: %v", err)
	}
	if !strings.Contains(ff.Content, "type Config struct") || !strings.Contains(ff.Content, "VERBATIM Important") {
		t.Fatalf("expected type and kept symbol verbatim:\n%s", ff.Content)
	}
	if !strings.Contains(ff.Content, "STUB lines 9-11 | retrieve:demo.go::Unrelated") || strings.Contains(ff.Content, "noise") {
		t.Fatalf("expected Unrelated folded into stub:\n%s", ff.Content)
	}
	if strings.Contains(ff.Content, "sk-proj-") || !strings.Contains(ff.Content, "[REDACTED_SECRET]") {
		t.Fatalf("expected secret redaction in folded file:\n%s", ff.Content)
	}
}
