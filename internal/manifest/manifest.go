package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	astindex "github.com/Raghava44u/OJAS-Token-Optimization/internal/ast"
)

// Pointer references an original local artifact (source file, symbol, or raw log).
type Pointer struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"` // "log", "file", "symbol"
	Target   string `json:"target"`
	Checksum string `json:"checksum,omitempty"`
}

// BaseManifest stores stable repository architecture and contracts.
type BaseManifest struct {
	Version      int               `json:"version"`
	RepoPath     string            `json:"repo_path"`
	Languages    map[string]int    `json:"languages"`
	TotalFiles   int               `json:"total_files"`
	KeyContracts []string          `json:"key_contracts"`
	SymbolMap    []string          `json:"symbol_map,omitempty"`
	Decisions    []string          `json:"decisions,omitempty"`
	FileHashes   map[string]string `json:"file_hashes"`
	CreatedAt    time.Time         `json:"created_at"`
}

// DeltaEntry records incremental changes since the BaseManifest.
type DeltaEntry struct {
	Turn          int       `json:"turn"`
	ModifiedFiles []string  `json:"modified_files,omitempty"`
	DeletedFiles  []string  `json:"deleted_files,omitempty"`
	Errors        []string  `json:"errors,omitempty"`
	Summary       string    `json:"summary"`
	Timestamp     time.Time `json:"timestamp"`
}

// ContextManifest combines Base + Delta + Pointers for compact prompt injection.
type ContextManifest struct {
	Base     BaseManifest `json:"base"`
	Deltas   []DeltaEntry `json:"deltas"`
	Pointers []Pointer    `json:"pointers"`
	Stale    []string     `json:"stale_files,omitempty"`
}

// BuildFromIndex creates or updates a Base + Delta manifest from an AST RepoIndex.
func BuildFromIndex(idx *astindex.RepoIndex, prev *ContextManifest, deltaSummary string, errors []string) *ContextManifest {
	hashes := make(map[string]string, len(idx.Files))
	var contracts []string
	var relPaths []string
	for rel, fi := range idx.Files {
		hashes[rel] = fi.SHA256
		relPaths = append(relPaths, rel)
		for _, sym := range fi.Symbols {
			if sym.Exported && (sym.Kind == astindex.KindInterface || sym.Kind == astindex.KindStruct || sym.Kind == astindex.KindType) {
				contracts = append(contracts, fmt.Sprintf("%s:%s", rel, sym.Name))
			}
		}
	}
	sort.Strings(contracts)
	if len(contracts) > 25 {
		contracts = contracts[:25]
	}

	// Build a compact per-file symbol map covering EVERY indexed file and its
	// important symbols (functions/classes/interfaces/types) without full bodies.
	sort.Strings(relPaths)
	symbolMap := make([]string, 0, len(relPaths))
	for _, rel := range relPaths {
		fi := idx.Files[rel]
		if fi == nil {
			continue
		}
		var names []string
		for _, sym := range fi.Symbols {
			if sym.Exported || sym.Kind == astindex.KindClass || sym.Kind == astindex.KindInterface || sym.Kind == astindex.KindStruct || sym.Kind == astindex.KindType {
				names = append(names, sym.Name)
			}
		}
		if len(names) == 0 {
			for _, sym := range fi.Symbols {
				names = append(names, sym.Name)
			}
		}
		if len(names) > 10 {
			names = append(names[:10], fmt.Sprintf("+%d", len(names)-10))
		}
		if len(names) > 0 {
			symbolMap = append(symbolMap, fmt.Sprintf("%s: %s", rel, strings.Join(names, ", ")))
		} else {
			symbolMap = append(symbolMap, rel)
		}
	}

	if prev == nil || prev.Base.RepoPath != idx.RepoPath {
		return &ContextManifest{
			Base: BaseManifest{
				Version:      1,
				RepoPath:     idx.RepoPath,
				Languages:    idx.Languages,
				TotalFiles:   len(idx.Files),
				KeyContracts: contracts,
				SymbolMap:    symbolMap,
				FileHashes:   hashes,
				CreatedAt:    time.Now().UTC(),
			},
			Deltas: []DeltaEntry{
				{
					Turn:      1,
					Errors:    errors,
					Summary:   deltaSummary,
					Timestamp: time.Now().UTC(),
				},
			},
		}
	}

	var modified, deleted []string
	for rel, h := range hashes {
		if oldH, ok := prev.Base.FileHashes[rel]; !ok || oldH != h {
			modified = append(modified, rel)
		}
	}
	for rel := range prev.Base.FileHashes {
		if _, ok := hashes[rel]; !ok {
			deleted = append(deleted, rel)
		}
	}
	sort.Strings(modified)
	sort.Strings(deleted)

	nextTurn := 1
	if len(prev.Deltas) > 0 {
		nextTurn = prev.Deltas[len(prev.Deltas)-1].Turn + 1
	}
	deltas := append([]DeltaEntry(nil), prev.Deltas...)
	deltas = append(deltas, DeltaEntry{
		Turn:          nextTurn,
		ModifiedFiles: modified,
		DeletedFiles:  deleted,
		Errors:        errors,
		Summary:       deltaSummary,
		Timestamp:     time.Now().UTC(),
	})
	// Keep only the latest 3 deltas in active prompt; older turns are folded
	if len(deltas) > 3 {
		deltas = deltas[len(deltas)-3:]
	}

	return &ContextManifest{
		Base: BaseManifest{
			Version:      prev.Base.Version,
			RepoPath:     prev.Base.RepoPath,
			Languages:    idx.Languages,
			TotalFiles:   len(idx.Files),
			KeyContracts: contracts,
			SymbolMap:    symbolMap,
			FileHashes:   hashes,
			CreatedAt:    prev.Base.CreatedAt,
		},
		Deltas:   deltas,
		Pointers: prev.Pointers,
		Stale:    modified,
	}
}

// AddPointer registers an artifact pointer (e.g., log_01) with checksum.
func (m *ContextManifest) AddPointer(kind, target, content string) string {
	id := fmt.Sprintf("%s_%02d", kind, len(m.Pointers)+1)
	sum := sha256.Sum256([]byte(content))
	m.Pointers = append(m.Pointers, Pointer{
		ID:       id,
		Kind:     kind,
		Target:   target,
		Checksum: hex.EncodeToString(sum[:8]),
	})
	return id
}

// RenderCompact formats the Base + Delta + Pointers into a minimal LLM-ready block.
func (m *ContextManifest) RenderCompact() string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("BASE_MANIFEST[v%d|files=%d]: repo=%s; langs=%v; contracts=[%s]\n",
		m.Base.Version, m.Base.TotalFiles, filepath.Base(m.Base.RepoPath),
		m.Base.Languages, strings.Join(m.Base.KeyContracts, ", ")))

	if len(m.Base.SymbolMap) > 0 {
		// On Turn 2+ (when deltas track modifications), emit only changed files'
		// symbol lines instead of re-sending the entire repository map.
		if len(m.Deltas) > 1 {
			latest := m.Deltas[len(m.Deltas)-1]
			if len(latest.ModifiedFiles) > 0 {
				modSet := make(map[string]bool, len(latest.ModifiedFiles))
				for _, f := range latest.ModifiedFiles {
					modSet[f] = true
				}
				b.WriteString("SYMBOL_MAP_DELTA (changed files only):\n")
				for _, line := range m.Base.SymbolMap {
					key := line
					if idx := strings.Index(line, ": "); idx >= 0 {
						key = line[:idx]
					}
					if modSet[key] {
						b.WriteString("  " + line + "\n")
					}
				}
			}
		} else {
			b.WriteString("SYMBOL_MAP (all files):\n")
			for _, line := range m.Base.SymbolMap {
				b.WriteString("  " + line + "\n")
			}
		}
	}

	if len(m.Deltas) > 0 {
		latest := m.Deltas[len(m.Deltas)-1]
		b.WriteString(fmt.Sprintf("DELTA[turn=%d]: %s", latest.Turn, latest.Summary))
		if len(latest.ModifiedFiles) > 0 {
			b.WriteString(fmt.Sprintf(" | modified=[%s]", strings.Join(latest.ModifiedFiles, ", ")))
		}
		if len(latest.DeletedFiles) > 0 {
			b.WriteString(fmt.Sprintf(" | deleted=[%s]", strings.Join(latest.DeletedFiles, ", ")))
		}
		b.WriteString("\n")
	}

	if len(m.Pointers) > 0 {
		var ptrs []string
		for _, p := range m.Pointers {
			ptrs = append(ptrs, fmt.Sprintf("%s=%s", p.ID, p.Target))
		}
		b.WriteString(fmt.Sprintf("POINTERS: [%s]\n", strings.Join(ptrs, ", ")))
	}
	return b.String()
}

// Load reads a previously persisted ContextManifest from disk.
func Load(path string) (*ContextManifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m ContextManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// Save writes the manifest to disk.
func Save(path string, m *ContextManifest) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}
