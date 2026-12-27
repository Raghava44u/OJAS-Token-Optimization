package retrieval

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	astindex "github.com/Raghava44u/OJAS-Token-Optimization/internal/ast"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/security"
)

// RetrieveSymbol returns the verbatim source implementation of a symbol (or file:start-end)
// after validating path traversal safety and redacting secrets.
func RetrieveSymbol(repoRoot string, idx *astindex.RepoIndex, relPath, symbolName string) (string, error) {
	safePath, err := security.SafeJoin(repoRoot, relPath)
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(safePath)
	if err != nil {
		return "", err
	}
	src := security.RedactSecrets(string(raw))
	if symbolName == "" || idx == nil {
		return src, nil
	}

	norm := filepath.ToSlash(relPath)
	fi, ok := idx.Files[norm]
	if !ok {
		return "", fmt.Errorf("file not found in index: %s", relPath)
	}
	lines := strings.Split(src, "\n")
	for _, sym := range fi.Symbols {
		if sym.Name == symbolName || sym.ID == symbolName {
			start := max(1, sym.StartLine) - 1
			end := min(len(lines), sym.EndLine)
			if start < end {
				return strings.Join(lines[start:end], "\n"), nil
			}
		}
	}
	return "", fmt.Errorf("symbol %q not found in %s", symbolName, relPath)
}

// RetrieveLog returns the full original raw log artifact stored under ~/.ojas/logs/<id>.log.
func RetrieveLog(logsDir, logID string) (string, error) {
	cleanID := filepath.Base(logID)
	if !strings.HasSuffix(cleanID, ".log") {
		cleanID += ".log"
	}
	safePath, err := security.SafeJoin(logsDir, cleanID)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(safePath)
	if err != nil {
		return "", err
	}
	return security.RedactSecrets(string(b)), nil
}
