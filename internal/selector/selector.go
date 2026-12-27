package selector

import (
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	astindex "github.com/Raghava44u/OJAS-Token-Optimization/internal/ast"
)

// SelectionRequest specifies inputs for local context selection.
type SelectionRequest struct {
	Query        string
	ErrorRefs    []string // e.g., ["tests/checkout.test.js:29"]
	MaxFiles     int
	IncludeTests bool
}

// FileScore ranks a file and its relevant symbols for a given task.
type FileScore struct {
	Path            string   `json:"path"`
	Score           int      `json:"score"`
	Reasons         []string `json:"reasons"`
	RelevantSymbols []string `json:"relevant_symbols"`
}

var tokenRe = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]{2,}`)

// SelectRelevant ranks repository files and symbols locally without LLM calls.
func SelectRelevant(idx *astindex.RepoIndex, req SelectionRequest) []FileScore {
	if idx == nil || len(idx.Files) == 0 {
		return nil
	}
	maxFiles := req.MaxFiles
	arch := architectureIntent.MatchString(req.Query)
	g := dependencies(idx)
	if maxFiles <= 0 {
		maxFiles = min(16, 3+len(idx.Files)/10)
		if arch {
			maxFiles = 32
		}
	}

	queryTokens := extractKeywords(req.Query)
	if arch {
		delete(queryTokens, "request")
	}
	gitModified := getGitModifiedFiles(idx.RepoPath)

	// Build error file set
	errorFiles := make(map[string]bool)
	for _, ref := range req.ErrorRefs {
		parts := strings.SplitN(ref, ":", 2)
		if parts[0] != "" {
			errorFiles[filepath.ToSlash(parts[0])] = true
		}
	}

	scores := make([]FileScore, 0, len(idx.Files))
	seedSymbols := make(map[string]bool)

	for rel, fi := range idx.Files {
		score := 0
		var reasons []string
		var relSyms []string

		if arch {
			if testPath.MatchString(rel) {
				continue
			}
			score, reasons, relSyms = architectureScore(g, rel, fi)
		}
		// 1. Direct error file hit
		for ef := range errorFiles {
			if strings.HasSuffix(rel, ef) || rel == ef {
				score += 50
				reasons = append(reasons, "error_stack_hit")
				break
			}
		}

		// 2. Git-modified file boost
		if gitModified[rel] {
			score += 25
			reasons = append(reasons, "git_modified")
		}

		// 3. Path keyword match
		lowerRel := strings.ToLower(rel)
		for qt := range queryTokens {
			if strings.Contains(lowerRel, qt) {
				score += 15
				reasons = append(reasons, "path_match:"+qt)
			}
		}

		// 4. Symbol name & call matches
		for _, sym := range fi.Symbols {
			lowerSym := strings.ToLower(sym.Name)
			if queryTokens[lowerSym] {
				score += 40
				relSyms = append(relSyms, sym.Name)
				seedSymbols[sym.Name] = true
				reasons = append(reasons, "symbol_match:"+sym.Name)
			}
			for _, call := range sym.Calls {
				if queryTokens[strings.ToLower(call)] {
					score += 20
					relSyms = append(relSyms, sym.Name)
					reasons = append(reasons, "calls:"+call)
					break
				}
			}
		}

		// 5. Test file boost if requested
		if req.IncludeTests && (strings.Contains(lowerRel, "test") || strings.Contains(lowerRel, "spec")) {
			score += 10
			reasons = append(reasons, "test_file")
		}

		if score > 0 {
			scores = append(scores, FileScore{
				Path:            rel,
				Score:           score,
				Reasons:         uniqueStrings(reasons),
				RelevantSymbols: uniqueStrings(relSyms),
			})
		}
	}

	// 1-hop dependency / call-graph expansion
	for i := range scores {
		fi := idx.Files[scores[i].Path]
		if fi == nil {
			continue
		}
		for _, sym := range fi.Symbols {
			for _, call := range sym.Calls {
				if seedSymbols[call] {
					scores[i].Score += 15
					scores[i].RelevantSymbols = uniqueStrings(append(scores[i].RelevantSymbols, sym.Name))
					scores[i].Reasons = uniqueStrings(append(scores[i].Reasons, "1hop_caller:"+call))
				}
			}
		}
	}

	sort.Slice(scores, func(i, j int) bool {
		if scores[i].Score == scores[j].Score {
			return scores[i].Path < scores[j].Path
		}
		return scores[i].Score > scores[j].Score
	})

	if arch {
		// Prefer breadth before spending any remaining budget on sibling files.
		seen := map[string]bool{}
		var first, rest []FileScore
		for _, sc := range scores {
			dir := path.Dir(sc.Path)
			if seen[dir] {
				if len(sc.RelevantSymbols) > 0 || req.MaxFiles > 0 {
					rest = append(rest, sc)
				}
			} else {
				first = append(first, sc)
				seen[dir] = true
			}
		}
		scores = append(first, rest...)
	}
	if len(scores) > maxFiles {
		scores = scores[:maxFiles]
	}

	// Pull in direct 1-hop local imported files as skeleton stubs when no hard
	// MaxFiles cap is imposed, preventing missing_dependencies like validators.js.
	if req.MaxFiles <= 0 {
		selectedSet := make(map[string]bool, len(scores))
		for _, sc := range scores {
			selectedSet[sc.Path] = true
		}
		var extras []FileScore
		for _, sc := range scores {
			for _, depFile := range g.importFiles[sc.Path] {
				if selectedSet[depFile] {
					continue
				}
				if _, ok := idx.Files[depFile]; ok {
					selectedSet[depFile] = true
					extras = append(extras, FileScore{
						Path:    depFile,
						Score:   1,
						Reasons: []string{"1hop_import_dep:" + sc.Path},
					})
				}
			}
		}
		scores = append(scores, extras...)
	}

	return scores
}

func extractKeywords(q string) map[string]bool {
	stop := map[string]bool{
		"the": true, "and": true, "for": true, "with": true, "that": true,
		"this": true, "from": true, "fix": true, "make": true, "all": true,
		"pass": true, "not": true, "without": true, "return": true, "only": true,
	}
	out := make(map[string]bool)
	for _, m := range tokenRe.FindAllString(q, -1) {
		l := strings.ToLower(m)
		if !stop[l] {
			out[l] = true
		}
	}
	return out
}

func getGitModifiedFiles(repoPath string) map[string]bool {
	out := make(map[string]bool)
	cmd := exec.Command("git", "-C", repoPath, "status", "--porcelain")
	b, err := cmd.Output()
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(b), "\n") {
		if len(line) > 3 {
			f := strings.TrimSpace(line[3:])
			out[filepath.ToSlash(f)] = true
		}
	}
	return out
}

func uniqueStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
