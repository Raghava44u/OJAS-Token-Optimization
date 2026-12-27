package astindex

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// SymbolKind represents the type of code symbol extracted from an AST.
type SymbolKind string

const (
	KindFunction  SymbolKind = "function"
	KindMethod    SymbolKind = "method"
	KindClass     SymbolKind = "class"
	KindInterface SymbolKind = "interface"
	KindStruct    SymbolKind = "struct"
	KindType      SymbolKind = "type"
	KindVariable  SymbolKind = "variable"
)

// Symbol holds AST metadata for a single code element.
type Symbol struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Kind      SymbolKind `json:"kind"`
	Signature string     `json:"signature"`
	File      string     `json:"file"`
	StartLine int        `json:"start_line"`
	EndLine   int        `json:"end_line"`
	Exported  bool       `json:"exported"`
	Calls     []string   `json:"calls,omitempty"`
}

// FileIndex holds parsed AST information for a single file.
type FileIndex struct {
	Path      string    `json:"path"`
	Language  string    `json:"language"`
	SHA256    string    `json:"sha256"`
	ModTime   int64     `json:"mod_time"`
	Size      int64     `json:"size"`
	LineCount int       `json:"line_count"`
	Imports   []string  `json:"imports,omitempty"`
	Symbols   []Symbol  `json:"symbols,omitempty"`
	IndexedAt time.Time `json:"indexed_at"`
}

// RepoIndex is the complete local AST & dependency index for a repository.
type RepoIndex struct {
	Version      int                   `json:"version"`
	RepoPath     string                `json:"repo_path"`
	LastIndexed  time.Time             `json:"last_indexed"`
	Status       string                `json:"status"` // "ready", "indexing", "interrupted"
	Languages    map[string]int        `json:"languages"`
	Files        map[string]*FileIndex `json:"files"`
	Dependencies map[string][]string   `json:"dependencies"` // file -> imported/referenced targets
	GitHead      string                `json:"git_head,omitempty"`
}

var supportedExts = map[string]string{
	".go":   "go",
	".ts":   "typescript",
	".tsx":  "typescript",
	".js":   "javascript",
	".jsx":  "javascript",
	".mjs":  "javascript",
	".py":   "python",
	".java": "java",
	".rs":   "rust",
}

var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "dist": true, "build": true,
	"target": true, ".next": true, "vendor": true, "__pycache__": true,
	".venv": true, "venv": true, ".ojas": true,
}

// DetectLanguage returns the supported language name for a file path.
func DetectLanguage(path string) (string, bool) {
	lang, ok := supportedExts[strings.ToLower(filepath.Ext(path))]
	return lang, ok
}

// IndexRepo performs initial or incremental AST indexing on repoPath.
// If existingIndex is non-nil, only changed/added/deleted files are reprocessed.
func IndexRepo(repoPath string, existing *RepoIndex) (*RepoIndex, *IndexStats, error) {
	absRepo, err := filepath.Abs(repoPath)
	if err != nil {
		return nil, nil, err
	}

	idx := &RepoIndex{
		Version:      1,
		RepoPath:     absRepo,
		LastIndexed:  time.Now().UTC(),
		Status:       "indexing",
		Languages:    make(map[string]int),
		Files:        make(map[string]*FileIndex),
		Dependencies: make(map[string][]string),
		GitHead:      readGitHead(absRepo),
	}
	if existing != nil && existing.RepoPath == absRepo {
		for k, v := range existing.Files {
			idx.Files[k] = v
		}
	}

	stats := &IndexStats{}
	seen := make(map[string]bool)

	err = filepath.WalkDir(absRepo, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		lang, ok := DetectLanguage(path)
		if !ok {
			return nil
		}
		rel, err := filepath.Rel(absRepo, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		seen[rel] = true
		idx.Languages[lang]++

		info, err := d.Info()
		if err != nil {
			return nil
		}

		// Incremental check: fast stat check before hashing
		if prev, exists := idx.Files[rel]; exists {
			if prev.ModTime == info.ModTime().UnixNano() && prev.Size == info.Size() {
				stats.SkippedFiles++
				return nil
			}
		}

		raw, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		sum := sha256.Sum256(raw)
		hashHex := hex.EncodeToString(sum[:])

		if prev, exists := idx.Files[rel]; exists && prev.SHA256 == hashHex {
			prev.ModTime = info.ModTime().UnixNano()
			stats.SkippedFiles++
			return nil
		}

		fi := parseFile(rel, lang, raw, hashHex, info.ModTime().UnixNano(), info.Size())
		idx.Files[rel] = fi
		stats.ParsedFiles++
		return nil
	})
	if err != nil {
		idx.Status = "interrupted"
		return idx, stats, err
	}

	// Deletion tracking
	for rel := range idx.Files {
		if !seen[rel] {
			delete(idx.Files, rel)
			stats.DeletedFiles++
		}
	}

	// Rebuild dependency map
	for rel, fi := range idx.Files {
		if len(fi.Imports) > 0 {
			idx.Dependencies[rel] = fi.Imports
		}
	}

	idx.Status = "ready"
	idx.LastIndexed = time.Now().UTC()
	stats.TotalFiles = len(idx.Files)
	for _, fi := range idx.Files {
		stats.TotalSymbols += len(fi.Symbols)
	}
	return idx, stats, nil
}

// IndexStats summarizes work performed during an indexing pass.
type IndexStats struct {
	TotalFiles   int `json:"total_files"`
	ParsedFiles  int `json:"parsed_files"`
	SkippedFiles int `json:"skipped_files"`
	DeletedFiles int `json:"deleted_files"`
	TotalSymbols int `json:"total_symbols"`
}

// SaveIndex writes the repository index to disk atomically.
func SaveIndex(indexPath string, idx *RepoIndex) error {
	if err := os.MkdirAll(filepath.Dir(indexPath), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	tmp := indexPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, indexPath)
}

// LoadIndex loads a persisted repository index if present.
func LoadIndex(indexPath string) (*RepoIndex, error) {
	b, err := os.ReadFile(indexPath)
	if err != nil {
		return nil, err
	}
	var idx RepoIndex
	if err := json.Unmarshal(b, &idx); err != nil {
		return nil, err
	}
	return &idx, nil
}

func readGitHead(repoPath string) string {
	cmd := exec.Command("git", "-C", repoPath, "rev-parse", "--short", "HEAD")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func parseFile(rel, lang string, raw []byte, hashHex string, modTime, size int64) *FileIndex {
	src := string(raw)
	lines := strings.Split(src, "\n")
	fi := &FileIndex{
		Path:      rel,
		Language:  lang,
		SHA256:    hashHex,
		ModTime:   modTime,
		Size:      size,
		LineCount: len(lines),
		IndexedAt: time.Now().UTC(),
	}

	if lang == "go" {
		parseGoAST(rel, src, lines, fi)
		return fi
	}
	parseGenericAST(rel, lang, src, lines, fi)
	return fi
}

func parseGoAST(rel, src string, lines []string, fi *FileIndex) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, rel, src, parser.ParseComments)
	if err != nil {
		parseGenericAST(rel, "go", src, lines, fi)
		return
	}
	for _, imp := range file.Imports {
		fi.Imports = append(fi.Imports, strings.Trim(imp.Path.Value, `"`))
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			start := fset.Position(d.Pos()).Line
			end := fset.Position(d.End()).Line
			sig := strings.TrimSpace(lines[start-1])
			if idx := strings.Index(sig, "{"); idx != -1 {
				sig = strings.TrimSpace(sig[:idx])
			}
			kind := KindFunction
			if d.Recv != nil {
				kind = KindMethod
			}
			calls := extractGoCalls(d.Body)
			fi.Symbols = append(fi.Symbols, Symbol{
				ID:        rel + "::" + d.Name.Name,
				Name:      d.Name.Name,
				Kind:      kind,
				Signature: sig,
				File:      rel,
				StartLine: start,
				EndLine:   end,
				Exported:  ast.IsExported(d.Name.Name),
				Calls:     calls,
			})
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				if ts, ok := spec.(*ast.TypeSpec); ok {
					start := fset.Position(ts.Pos()).Line
					end := fset.Position(ts.End()).Line
					kind := KindType
					switch ts.Type.(type) {
					case *ast.StructType:
						kind = KindStruct
					case *ast.InterfaceType:
						kind = KindInterface
					}
					fi.Symbols = append(fi.Symbols, Symbol{
						ID:        rel + "::" + ts.Name.Name,
						Name:      ts.Name.Name,
						Kind:      kind,
						Signature: strings.TrimSpace(lines[start-1]),
						File:      rel,
						StartLine: start,
						EndLine:   end,
						Exported:  ast.IsExported(ts.Name.Name),
					})
				}
			}
		}
	}
}

func extractGoCalls(body *ast.BlockStmt) []string {
	if body == nil {
		return nil
	}
	seen := make(map[string]bool)
	var calls []string
	ast.Inspect(body, func(n ast.Node) bool {
		if ce, ok := n.(*ast.CallExpr); ok {
			switch fn := ce.Fun.(type) {
			case *ast.Ident:
				if !seen[fn.Name] {
					seen[fn.Name] = true
					calls = append(calls, fn.Name)
				}
			case *ast.SelectorExpr:
				if !seen[fn.Sel.Name] {
					seen[fn.Sel.Name] = true
					calls = append(calls, fn.Sel.Name)
				}
			}
		}
		return true
	})
	sort.Strings(calls)
	return calls
}

var (
	reTSImport = regexp.MustCompile(`(?:import|from)\s+['"]([^'"]+)['"]`)
	rePyImport = regexp.MustCompile(`^(?:from\s+([A-Za-z0-9_.]+)\s+import|import\s+([A-Za-z0-9_.]+))`)
	reRsImport = regexp.MustCompile(`^use\s+([^;]+);`)
	reJvImport = regexp.MustCompile(`^import\s+([^;]+);`)

	reTSFunc   = regexp.MustCompile(`^(export\s+)?(async\s+)?function\s+([A-Za-z0-9_]+)`)
	reTSConst  = regexp.MustCompile(`^(export\s+)?const\s+([A-Za-z0-9_]+)\s*=\s*(?:async\s*)?\(`)
	reTSClass  = regexp.MustCompile(`^(export\s+)?(interface|type|class)\s+([A-Za-z0-9_]+)`)
	rePyDef    = regexp.MustCompile(`^(async\s+)?def\s+([A-Za-z0-9_]+)\s*\(`)
	rePyClass  = regexp.MustCompile(`^class\s+([A-Za-z0-9_]+)`)
	reRsFn     = regexp.MustCompile(`^(pub\s+)?(?:async\s+)?fn\s+([A-Za-z0-9_]+)`)
	reRsStruct = regexp.MustCompile(`^(pub\s+)?(struct|enum|trait)\s+([A-Za-z0-9_]+)`)
	reJavaMeth = regexp.MustCompile(`^(?:public|private|protected)\s+(?:static\s+)?[A-Za-z0-9_<>\[\]]+\s+([A-Za-z0-9_]+)\s*\(`)
	reJavaCls  = regexp.MustCompile(`^(?:public\s+)?(class|interface|enum)\s+([A-Za-z0-9_]+)`)
	reCall     = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
)

func parseGenericAST(rel, lang, _ string, lines []string, fi *FileIndex) {
	for i, rawLine := range lines {
		lineNum := i + 1
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "#") {
			continue
		}

		// Imports
		switch lang {
		case "typescript", "javascript":
			if m := reTSImport.FindStringSubmatch(trimmed); m != nil {
				fi.Imports = append(fi.Imports, m[1])
			}
		case "python":
			if m := rePyImport.FindStringSubmatch(trimmed); m != nil {
				imp := m[1]
				if imp == "" {
					imp = m[2]
				}
				fi.Imports = append(fi.Imports, imp)
			}
		case "rust":
			if m := reRsImport.FindStringSubmatch(trimmed); m != nil {
				fi.Imports = append(fi.Imports, m[1])
			}
		case "java":
			if m := reJvImport.FindStringSubmatch(trimmed); m != nil {
				fi.Imports = append(fi.Imports, m[1])
			}
		}

		// Symbols
		switch lang {
		case "typescript", "javascript":
			if m := reTSFunc.FindStringSubmatch(trimmed); m != nil {
				end := findBraceBlockEnd(lines, i)
				fi.Symbols = append(fi.Symbols, Symbol{
					ID: rel + "::" + m[3], Name: m[3], Kind: KindFunction,
					Signature: cleanSig(trimmed), File: rel, StartLine: lineNum, EndLine: end,
					Exported: strings.TrimSpace(m[1]) != "", Calls: extractGenericCalls(lines, i, end),
				})
			} else if m := reTSConst.FindStringSubmatch(trimmed); m != nil {
				end := findBraceBlockEnd(lines, i)
				fi.Symbols = append(fi.Symbols, Symbol{
					ID: rel + "::" + m[2], Name: m[2], Kind: KindFunction,
					Signature: cleanSig(trimmed), File: rel, StartLine: lineNum, EndLine: end,
					Exported: strings.TrimSpace(m[1]) != "", Calls: extractGenericCalls(lines, i, end),
				})
			} else if m := reTSClass.FindStringSubmatch(trimmed); m != nil {
				end := findBraceBlockEnd(lines, i)
				k := KindClass
				if m[2] == "interface" {
					k = KindInterface
				} else if m[2] == "type" {
					k = KindType
				}
				fi.Symbols = append(fi.Symbols, Symbol{
					ID: rel + "::" + m[3], Name: m[3], Kind: k,
					Signature: cleanSig(trimmed), File: rel, StartLine: lineNum, EndLine: end,
					Exported: strings.TrimSpace(m[1]) != "",
				})
			}
		case "python":
			if m := rePyDef.FindStringSubmatch(trimmed); m != nil {
				end := findIndentBlockEnd(lines, i)
				fi.Symbols = append(fi.Symbols, Symbol{
					ID: rel + "::" + m[2], Name: m[2], Kind: KindFunction,
					Signature: strings.TrimSuffix(trimmed, ":"), File: rel, StartLine: lineNum, EndLine: end,
					Exported: !strings.HasPrefix(m[2], "_"), Calls: extractGenericCalls(lines, i, end),
				})
			} else if m := rePyClass.FindStringSubmatch(trimmed); m != nil {
				end := findIndentBlockEnd(lines, i)
				fi.Symbols = append(fi.Symbols, Symbol{
					ID: rel + "::" + m[1], Name: m[1], Kind: KindClass,
					Signature: strings.TrimSuffix(trimmed, ":"), File: rel, StartLine: lineNum, EndLine: end,
					Exported: !strings.HasPrefix(m[1], "_"),
				})
			}
		case "rust":
			if m := reRsFn.FindStringSubmatch(trimmed); m != nil {
				end := findBraceBlockEnd(lines, i)
				fi.Symbols = append(fi.Symbols, Symbol{
					ID: rel + "::" + m[2], Name: m[2], Kind: KindFunction,
					Signature: cleanSig(trimmed), File: rel, StartLine: lineNum, EndLine: end,
					Exported: strings.TrimSpace(m[1]) != "", Calls: extractGenericCalls(lines, i, end),
				})
			} else if m := reRsStruct.FindStringSubmatch(trimmed); m != nil {
				end := findBraceBlockEnd(lines, i)
				fi.Symbols = append(fi.Symbols, Symbol{
					ID: rel + "::" + m[3], Name: m[3], Kind: KindStruct,
					Signature: cleanSig(trimmed), File: rel, StartLine: lineNum, EndLine: end,
					Exported: strings.TrimSpace(m[1]) != "",
				})
			}
		case "java":
			if m := reJavaMeth.FindStringSubmatch(trimmed); m != nil {
				end := findBraceBlockEnd(lines, i)
				fi.Symbols = append(fi.Symbols, Symbol{
					ID: rel + "::" + m[1], Name: m[1], Kind: KindMethod,
					Signature: cleanSig(trimmed), File: rel, StartLine: lineNum, EndLine: end,
					Exported: strings.HasPrefix(trimmed, "public"), Calls: extractGenericCalls(lines, i, end),
				})
			} else if m := reJavaCls.FindStringSubmatch(trimmed); m != nil {
				end := findBraceBlockEnd(lines, i)
				k := KindClass
				if m[1] == "interface" {
					k = KindInterface
				}
				fi.Symbols = append(fi.Symbols, Symbol{
					ID: rel + "::" + m[2], Name: m[2], Kind: k,
					Signature: cleanSig(trimmed), File: rel, StartLine: lineNum, EndLine: end,
					Exported: strings.HasPrefix(trimmed, "public"),
				})
			}
		}
	}
}

func cleanSig(line string) string {
	if idx := strings.Index(line, "{"); idx != -1 {
		return strings.TrimSpace(line[:idx])
	}
	return strings.TrimSpace(line)
}

func findBraceBlockEnd(lines []string, startIdx int) int {
	depth := 0
	opened := false
	seenParen := false
	parenDepth := 0
	for i := startIdx; i < len(lines); i++ {
		for _, ch := range lines[i] {
			if ch == '(' {
				seenParen = true
				parenDepth++
			} else if ch == ')' && parenDepth > 0 {
				parenDepth--
			}
			// Do not count braces inside parameter/return type annotations before ')' closes
			if seenParen && parenDepth > 0 {
				continue
			}
			if ch == '{' {
				depth++
				opened = true
			} else if ch == '}' {
				depth--
			}
		}
		if opened && depth <= 0 {
			return i + 1
		}
	}
	return startIdx + 1
}

func findIndentBlockEnd(lines []string, startIdx int) int {
	baseIndent := len(lines[startIdx]) - len(strings.TrimLeft(lines[startIdx], " \t"))
	last := startIdx + 1
	for i := startIdx + 1; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if t == "" {
			continue
		}
		indent := len(lines[i]) - len(strings.TrimLeft(lines[i], " \t"))
		if indent <= baseIndent {
			return last
		}
		last = i + 1
	}
	return last
}

func extractGenericCalls(lines []string, startIdx, endLine int) []string {
	seen := make(map[string]bool)
	var calls []string
	skip := map[string]bool{"if": true, "for": true, "while": true, "switch": true, "catch": true, "return": true, "function": true}
	for i := startIdx; i < endLine && i < len(lines); i++ {
		for _, m := range reCall.FindAllStringSubmatch(lines[i], -1) {
			name := m[1]
			if !skip[name] && !seen[name] {
				seen[name] = true
				calls = append(calls, name)
			}
		}
	}
	sort.Strings(calls)
	return calls
}
