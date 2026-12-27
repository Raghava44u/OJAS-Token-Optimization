package stub

import (
	"fmt"
	"os"
	"strings"

	astindex "github.com/Raghava44u/OJAS-Token-Optimization/internal/ast"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/security"
)

// FoldedFile represents a task-specific source representation where
// relevant symbols are kept verbatim and unrelated functions are folded into stubs.
type FoldedFile struct {
	Path          string   `json:"path"`
	Content       string   `json:"content"`
	KeptSymbols   []string `json:"kept_symbols"`
	FoldedSymbols []string `json:"folded_symbols"`
	OriginalBytes int      `json:"original_bytes"`
	FoldedBytes   int      `json:"folded_bytes"`
}

// FoldFile builds a task-specific representation of relPath without modifying the original file.
// Symbols in keepSymbols (or interfaces/types if keepInterfaces is true) are preserved verbatim.
func FoldFile(repoRoot, relPath string, fi *astindex.FileIndex, keepSymbols map[string]bool, keepInterfaces bool) (*FoldedFile, error) {
	safePath, err := security.SafeJoin(repoRoot, relPath)
	if err != nil {
		return nil, err
	}
	rawBytes, err := os.ReadFile(safePath)
	if err != nil {
		return nil, err
	}
	src := security.RedactSecrets(string(rawBytes))
	lines := strings.Split(src, "\n")

	if fi == nil || len(fi.Symbols) == 0 {
		return &FoldedFile{
			Path:          relPath,
			Content:       src,
			OriginalBytes: len(rawBytes),
			FoldedBytes:   len(src),
		}, nil
	}

	var out strings.Builder
	out.WriteString(fmt.Sprintf("// [OJAS-FILE: %s | lang=%s | lines=%d]\n", relPath, fi.Language, fi.LineCount))
	if len(fi.Imports) > 0 {
		out.WriteString(fmt.Sprintf("// imports: %s\n", strings.Join(fi.Imports, ", ")))
	}

	var kept, folded []string
	for _, sym := range fi.Symbols {
		isInterfaceOrType := sym.Kind == astindex.KindInterface || sym.Kind == astindex.KindType || sym.Kind == astindex.KindStruct
		shouldKeep := keepSymbols[sym.Name] || keepSymbols[sym.ID] || (keepInterfaces && isInterfaceOrType)

		if shouldKeep {
			start := max(1, sym.StartLine) - 1
			end := min(len(lines), sym.EndLine)
			if start < end {
				out.WriteString(fmt.Sprintf("\n// [VERBATIM %s lines %d-%d]\n", sym.Name, sym.StartLine, sym.EndLine))
				out.WriteString(strings.Join(lines[start:end], "\n"))
				out.WriteString("\n")
				kept = append(kept, sym.Name)
				continue
			}
		}

		// Fold unrelated symbol into a concise 1-line stub with retrieval pointer
		out.WriteString(fmt.Sprintf("// [STUB lines %d-%d | retrieve:%s::%s] %s\n",
			sym.StartLine, sym.EndLine, relPath, sym.Name, sym.Signature))
		folded = append(folded, sym.Name)
	}

	content := out.String()
	return &FoldedFile{
		Path:          relPath,
		Content:       content,
		KeptSymbols:   kept,
		FoldedSymbols: folded,
		OriginalBytes: len(rawBytes),
		FoldedBytes:   len(content),
	}, nil
}
