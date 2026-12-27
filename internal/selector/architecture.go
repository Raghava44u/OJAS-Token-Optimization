package selector

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	astindex "github.com/Raghava44u/OJAS-Token-Optimization/internal/ast"
)

var architectureIntent = regexp.MustCompile(`(?i)\b(architectur(e|al)|system design|repository overview|codebase overview|dependency graph|request[- ](processing[- ])?flow|module dependencies)\b`)
var testPath = regexp.MustCompile(`(^|/)(tests?|__tests__)/|[._](test|spec)\.|(^|/)test_`)

// Coverage measures distinct indexed production directories, not semantic completeness.
type Coverage struct {
	Architecture        bool     `json:"architecture_query"`
	IndexedFiles        int      `json:"indexed_files"`
	IncludedFiles       int      `json:"included_files"`
	ProductionModules   int      `json:"production_modules"`
	CoveredModules      []string `json:"covered_modules"`
	MissingDependencies []string `json:"missing_dependencies"`
}

type graph struct {
	modules     map[string]bool
	imports     map[string][]string
	importFiles map[string][]string
	incoming    map[string]int
}

// Resolve module-local Go imports and relative paths. External libraries do not
// count as omissions. Count each importing package only once per target.
func dependencies(idx *astindex.RepoIndex) graph {
	g := graph{map[string]bool{}, map[string][]string{}, map[string][]string{}, map[string]int{}}
	for f := range idx.Files {
		if !testPath.MatchString(f) {
			g.modules[path.Dir(f)] = true
		}
	}
	mod, _ := os.ReadFile(filepath.Join(idx.RepoPath, "go.mod"))
	prefix := ""
	for _, line := range strings.Split(string(mod), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "module" {
			prefix = strings.Trim(fields[1], `"`)
			break
		}
	}
	seen := map[[2]string]bool{}
	for f, fi := range idx.Files {
		if testPath.MatchString(f) {
			continue
		}
		from := path.Dir(f)
		for _, imp := range fi.Imports {
			var to string
			switch {
			case prefix != "" && strings.HasPrefix(imp, prefix+"/"):
				to = strings.TrimPrefix(imp, prefix+"/")
			case strings.HasPrefix(imp, "."):
				cand := path.Clean(path.Join(from, imp))
				if _, exact := idx.Files[cand]; exact {
					g.importFiles[f] = append(g.importFiles[f], cand)
					to = path.Dir(cand)
				} else if g.modules[cand] {
					to = cand
				} else {
					// Try common JS/TS/Python extensions when omitted
					matchedFile := ""
					for _, ext := range []string{".js", ".ts", ".jsx", ".tsx", ".mjs", ".py"} {
						if _, ok := idx.Files[cand+ext]; ok {
							matchedFile = cand + ext
							break
						}
					}
					if matchedFile != "" {
						g.importFiles[f] = append(g.importFiles[f], matchedFile)
						to = path.Dir(matchedFile)
					} else {
						to = path.Dir(cand)
					}
				}
			default:
				continue
			}
			if from == to || !g.modules[to] {
				continue
			}
			g.imports[f] = append(g.imports[f], to)
			edge := [2]string{from, to}
			if !seen[edge] {
				seen[edge] = true
				g.incoming[to]++
			}
		}
	}
	return g
}

func Measure(idx *astindex.RepoIndex, query string, included []string) Coverage {
	g := dependencies(idx)
	c := Coverage{
		Architecture: architectureIntent.MatchString(query),
		IndexedFiles: len(idx.Files), IncludedFiles: len(included),
		ProductionModules: len(g.modules), CoveredModules: []string{}, MissingDependencies: []string{},
	}
	covered := map[string]bool{}
	required := map[string]bool{}
	for _, f := range included {
		if !testPath.MatchString(f) {
			covered[path.Dir(f)] = true
		}
		for _, dep := range g.imports[f] {
			required[dep] = true
		}
	}
	for dir := range covered {
		c.CoveredModules = append(c.CoveredModules, dir)
	}
	for dir := range required {
		if !covered[dir] {
			c.MissingDependencies = append(c.MissingDependencies, dir)
		}
	}
	sort.Strings(c.CoveredModules)
	sort.Strings(c.MissingDependencies)
	return c
}

// Keep orchestration bodies as evidence of data flow, alongside type contracts.
func architectureScore(g graph, f string, fi *astindex.FileIndex) (int, []string, []string) {
	score := 10 + 12*min(8, g.incoming[path.Dir(f)]) + 10*min(8, len(g.imports[f]))
	reasons := []string{"architecture"}
	for _, dep := range g.imports[f] {
		reasons = append(reasons, "imports:"+dep)
	}
	var keep []string
	for _, s := range fi.Symbols {
		switch s.Name {
		case "main", "Optimize", "IndexRepository", "IndexRepo", "RunStdio", "handleToolCall", "Handler", "HandleOpenAIChat", "optimizeChatMessages", "SelectRelevant", "architectureScore", "dependencies", "FoldFile", "BuildFromIndex", "Distill":
			keep = append(keep, s.Name)
			score += 45
			reasons = append(reasons, "flow:"+s.Name)
		}
	}
	return score, reasons, keep
}
