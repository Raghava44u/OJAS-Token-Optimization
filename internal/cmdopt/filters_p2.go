package cmdopt

import (
	"fmt"
	"strings"
)

// ApplyBuiltInFilter dispatches to Priority 1 or Priority 2 command-specific filters,
// or falls back to structured/generic log compression.
func ApplyBuiltInFilter(spec CommandSpec, raw string, exitCode int, forceFilter string) FilterResult {
	if raw == "" {
		return FilterResult{Output: raw, FilterName: "none", OutputKind: OutputPlainText, Applied: false}
	}

	kind := DetectOutputKind(spec, raw)
	if kind == OutputJSON || kind == OutputJSONLines {
		if opt, ok := OptimizeStructured(kind, raw); ok {
			return FilterResult{Output: opt, FilterName: "structured_" + string(kind), OutputKind: kind, Applied: true}
		}
		return FilterResult{Output: raw, FilterName: "structured_passthrough", OutputKind: kind, Applied: false}
	}

	base := spec.BaseName
	if forceFilter != "" {
		base = strings.ToLower(forceFilter)
	}

	switch base {
	// Priority 1
	case "git":
		return filterGit(spec, raw, exitCode)
	case "go":
		return filterGo(spec, raw, exitCode)
	case "npm", "pnpm", "yarn", "tsc", "eslint", "jest", "vitest":
		return filterJS(spec, raw, exitCode)
	case "pytest", "pip", "ruff", "mypy":
		return filterPython(spec, raw, exitCode)
	case "ls", "tree", "grep", "rg", "find":
		return filterSearchAndFiles(spec, raw, exitCode)
	case "docker":
		return filterDocker(spec, raw, exitCode)

	// Priority 2
	case "kubectl":
		return filterKubectl(spec, raw, exitCode)
	case "cargo":
		return filterCargo(spec, raw, exitCode)
	case "gh":
		return filterGH(spec, raw, exitCode)
	case "terraform", "tofu":
		return filterTerraform(spec, raw, exitCode)
	case "helm":
		return filterHelm(spec, raw, exitCode)
	case "playwright":
		return filterPlaywright(spec, raw, exitCode)
	case "mvn", "gradle", "gradlew":
		return filterJVM(spec, raw, exitCode)
	case "dotnet":
		return filterDotnet(spec, raw, exitCode)
	}

	// Unsupported commands: only apply safe log compression if it looks like noisy logs
	// and is large enough to benefit; otherwise return raw unchanged.
	if len(strings.Split(raw, "\n")) > 30 {
		comp := CompressLogOutput(raw, 120)
		if len(comp) < len(raw) {
			return FilterResult{Output: comp, FilterName: "generic_log", OutputKind: OutputPlainText, Applied: true}
		}
	}
	return FilterResult{Output: raw, FilterName: "passthrough", OutputKind: kind, Applied: false}
}

func filterKubectl(spec CommandSpec, raw string, _ int) FilterResult {
	s := StripANSI(raw)
	if spec.Subcommand == "logs" {
		return FilterResult{Output: CompressLogOutput(s, 120), FilterName: "kubectl_logs", OutputKind: OutputStructuredLog, Applied: true}
	}
	return FilterResult{Output: SmartTruncate(s, 100), FilterName: "kubectl_" + spec.Subcommand, OutputKind: OutputTabular, Applied: true}
}

func filterCargo(spec CommandSpec, raw string, exitCode int) FilterResult {
	s := RemoveProgressLines(StripANSI(raw))
	if spec.Subcommand == "test" {
		lines := strings.Split(s, "\n")
		var kept []string
		passed := 0
		for _, l := range lines {
			t := strings.TrimSpace(l)
			if strings.HasPrefix(t, "test ") && strings.HasSuffix(t, "... ok") {
				passed++
				continue
			}
			if strings.HasPrefix(t, "Compiling ") || strings.HasPrefix(t, "Checking ") || strings.HasPrefix(t, "Finished ") {
				continue
			}
			if t != "" {
				kept = append(kept, l)
			}
		}
		if exitCode == 0 && len(kept) <= 2 && passed > 0 {
			return FilterResult{Output: fmt.Sprintf("cargo test: ok (%d tests passed)", passed), FilterName: "cargo_test", OutputKind: OutputTestReport, Applied: true}
		}
		return FilterResult{Output: SmartTruncate(DeduplicateLines(strings.Join(kept, "\n"), false), 120), FilterName: "cargo_test", OutputKind: OutputTestReport, Applied: true}
	}
	return FilterResult{Output: filterCompilerOrBuild(s, "cargo "+spec.Subcommand, exitCode), FilterName: "cargo_" + spec.Subcommand, OutputKind: OutputCompilerDiag, Applied: true}
}

func filterGH(spec CommandSpec, raw string, _ int) FilterResult {
	s := StripANSI(raw)
	return FilterResult{Output: SmartTruncate(DeduplicateLines(s, false), 100), FilterName: "gh_" + spec.Subcommand, OutputKind: OutputPlainText, Applied: true}
}

func filterTerraform(spec CommandSpec, raw string, _ int) FilterResult {
	s := StripANSI(raw)
	lines := strings.Split(s, "\n")
	var kept []string
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" || strings.HasPrefix(t, "Refreshing state...") || strings.Contains(t, ": Reading...") || strings.Contains(t, ": Read complete") {
			continue
		}
		kept = append(kept, l)
	}
	return FilterResult{Output: SmartTruncate(DeduplicateLines(strings.Join(kept, "\n"), false), 120), FilterName: "terraform_" + spec.Subcommand, OutputKind: OutputPlainText, Applied: true}
}

func filterHelm(spec CommandSpec, raw string, _ int) FilterResult {
	s := StripANSI(raw)
	return FilterResult{Output: SmartTruncate(DeduplicateLines(s, false), 80), FilterName: "helm_" + spec.Subcommand, OutputKind: OutputPlainText, Applied: true}
}

func filterPlaywright(_ CommandSpec, raw string, exitCode int) FilterResult {
	s := RemoveProgressLines(StripANSI(raw))
	lines := strings.Split(s, "\n")
	var kept []string
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "✓ ") || strings.HasPrefix(t, "ok ") {
			continue
		}
		if t != "" {
			kept = append(kept, l)
		}
	}
	if exitCode == 0 && len(kept) == 0 {
		return FilterResult{Output: "playwright: all tests passed", FilterName: "playwright", OutputKind: OutputTestReport, Applied: true}
	}
	return FilterResult{Output: SmartTruncate(DeduplicateLines(strings.Join(kept, "\n"), false), 120), FilterName: "playwright", OutputKind: OutputTestReport, Applied: true}
}

func filterJVM(spec CommandSpec, raw string, exitCode int) FilterResult {
	s := RemoveProgressLines(StripANSI(raw))
	lines := strings.Split(s, "\n")
	var kept []string
	for _, l := range lines {
		tl := strings.ToLower(strings.TrimSpace(l))
		if strings.HasPrefix(tl, "downloading from ") || strings.HasPrefix(tl, "downloaded from ") || strings.HasPrefix(tl, "> task ") {
			continue
		}
		if tl != "" {
			kept = append(kept, l)
		}
	}
	return FilterResult{Output: filterCompilerOrBuild(strings.Join(kept, "\n"), spec.BaseName, exitCode), FilterName: spec.BaseName, OutputKind: OutputCompilerDiag, Applied: true}
}

func filterDotnet(spec CommandSpec, raw string, exitCode int) FilterResult {
	s := RemoveProgressLines(StripANSI(raw))
	return FilterResult{Output: filterCompilerOrBuild(s, "dotnet "+spec.Subcommand, exitCode), FilterName: "dotnet_" + spec.Subcommand, OutputKind: OutputCompilerDiag, Applied: true}
}
