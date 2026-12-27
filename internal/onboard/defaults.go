package onboard

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	ruleBeginMarker = "<!-- OJAS-LAYER:BEGIN -->"
	ruleEndMarker   = "<!-- OJAS-LAYER:END -->"
)

const defaultRuleText = `<!-- OJAS-LAYER:BEGIN -->
## OJAS-Layer Context Optimization
- Before reading multiple source files to understand or edit a repository, call ` + "`ojas_select_context`" + ` first to get the compact AST symbol map, folded code, and 1-hop imports.
- For long or noisy terminal/build/test logs, call ` + "`ojas_distill_log`" + ` to extract only errors, warnings, and ` + "`file:line`" + ` references.
- When you need the full body of a stubbed function, call ` + "`ojas_retrieve_symbol`" + ` instead of reading the whole file.
- For tiny 1-file edits where you already know the exact line, reading the file directly is fine.
<!-- OJAS-LAYER:END -->`

func hookCmd(exe, client string) string {
	if exe == "" {
		return "ojas hook " + client
	}
	if strings.ContainsAny(exe, " \t") {
		return fmt.Sprintf("\"%s\" hook %s", exe, client)
	}
	return exe + " hook " + client
}

func readJSONObject(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return map[string]any{}, nil
	}
	var obj map[string]any
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, fmt.Errorf("existing JSON in %s could not be parsed: %w", path, err)
	}
	if obj == nil {
		obj = map[string]any{}
	}
	return obj, nil
}

func writeJSONObject(path string, obj map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	out, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(out, '\n'), 0600)
}

func containsOJASHook(list []any) bool {
	for _, item := range list {
		raw, err := json.Marshal(item)
		if err == nil && strings.Contains(string(raw), "hook ") && strings.Contains(string(raw), "ojas") {
			return true
		}
	}
	return false
}

func removeOJASHooks(list []any) []any {
	var kept []any
	for _, item := range list {
		raw, err := json.Marshal(item)
		if err == nil && strings.Contains(string(raw), "hook ") && strings.Contains(string(raw), "ojas") {
			continue
		}
		kept = append(kept, item)
	}
	return kept
}

// InstallUserHooks safely merges user-scoped OJAS PostToolUse hooks for supported
// clients without overwriting existing unrelated hook registrations.
func InstallUserHooks(homeDir, exe string, clientIDs []string) ([]string, error) {
	var installed []string
	seen := map[string]bool{}
	for _, id := range clientIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		switch id {
		case "antigravity":
			p := filepath.Join(homeDir, ".gemini", "config", "hooks.json")
			obj, err := readJSONObject(p)
			if err != nil {
				continue
			}
			obj["ojas-layer"] = map[string]any{
				"PostToolUse": []any{
					map[string]any{
						"matcher": "run_command",
						"hooks": []any{
							map[string]any{"type": "command", "command": hookCmd(exe, "antigravity"), "timeout": 5},
						},
					},
				},
			}
			if err := writeJSONObject(p, obj); err == nil {
				installed = append(installed, "antigravity -> "+p)
			}
		case "cursor":
			p := filepath.Join(homeDir, ".cursor", "hooks.json")
			obj, err := readJSONObject(p)
			if err != nil {
				continue
			}
			if _, ok := obj["version"]; !ok {
				obj["version"] = 1
			}
			hooksMap, _ := obj["hooks"].(map[string]any)
			if hooksMap == nil {
				hooksMap = map[string]any{}
			}
			list, _ := hooksMap["postToolUse"].([]any)
			if !containsOJASHook(list) {
				list = append(list, map[string]any{
					"matcher": "MCP:.*",
					"command": hookCmd(exe, "cursor"),
				})
				hooksMap["postToolUse"] = list
				obj["hooks"] = hooksMap
				if err := writeJSONObject(p, obj); err == nil {
					installed = append(installed, "cursor -> "+p)
				}
			} else {
				installed = append(installed, "cursor (already configured)")
			}
		case "claude":
			p := filepath.Join(homeDir, ".claude", "settings.json")
			obj, err := readJSONObject(p)
			if err != nil {
				continue
			}
			hooksMap, _ := obj["hooks"].(map[string]any)
			if hooksMap == nil {
				hooksMap = map[string]any{}
			}
			list, _ := hooksMap["PostToolUse"].([]any)
			if !containsOJASHook(list) {
				list = append(list, map[string]any{
					"matcher": "^Bash$",
					"hooks": []any{
						map[string]any{"type": "command", "command": hookCmd(exe, "claude"), "timeout": 5},
					},
				})
				hooksMap["PostToolUse"] = list
				obj["hooks"] = hooksMap
				if err := writeJSONObject(p, obj); err == nil {
					installed = append(installed, "claude -> "+p)
				}
			} else {
				installed = append(installed, "claude (already configured)")
			}
		}
	}
	return installed, nil
}

// RemoveUserHooks removes only OJAS-owned entries from user-scoped hook configs.
func RemoveUserHooks(homeDir string) {
	// Antigravity
	ap := filepath.Join(homeDir, ".gemini", "config", "hooks.json")
	if obj, err := readJSONObject(ap); err == nil {
		if _, ok := obj["ojas-layer"]; ok {
			delete(obj, "ojas-layer")
			_ = writeJSONObject(ap, obj)
		}
	}
	// Cursor
	cp := filepath.Join(homeDir, ".cursor", "hooks.json")
	if obj, err := readJSONObject(cp); err == nil {
		if hooksMap, ok := obj["hooks"].(map[string]any); ok {
			if list, ok := hooksMap["postToolUse"].([]any); ok {
				filtered := removeOJASHooks(list)
				if len(filtered) == 0 {
					delete(hooksMap, "postToolUse")
				} else {
					hooksMap["postToolUse"] = filtered
				}
				obj["hooks"] = hooksMap
				_ = writeJSONObject(cp, obj)
			}
		}
	}
	// Claude
	clp := filepath.Join(homeDir, ".claude", "settings.json")
	if obj, err := readJSONObject(clp); err == nil {
		if hooksMap, ok := obj["hooks"].(map[string]any); ok {
			if list, ok := hooksMap["PostToolUse"].([]any); ok {
				filtered := removeOJASHooks(list)
				if len(filtered) == 0 {
					delete(hooksMap, "PostToolUse")
				} else {
					hooksMap["PostToolUse"] = filtered
				}
				obj["hooks"] = hooksMap
				_ = writeJSONObject(clp, obj)
			}
		}
	}
}

func ruleTargets(homeDir string, clientIDs []string) []string {
	var paths []string
	seen := map[string]bool{}
	for _, id := range clientIDs {
		var p string
		switch id {
		case "claude":
			p = filepath.Join(homeDir, ".claude", "CLAUDE.md")
		case "antigravity", "gemini":
			p = filepath.Join(homeDir, ".gemini", "GEMINI.md")
		case "cursor":
			p = filepath.Join(homeDir, ".cursor", "rules", "ojas-layer.mdc")
		}
		if p != "" && !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	return paths
}

// InstallDefaultRules writes a bounded OJAS instruction block into user-level rule
// files so connected agents prefer ojas_select_context and ojas_distill_log by default.
func InstallDefaultRules(homeDir string, clientIDs []string) ([]string, error) {
	var updated []string
	for _, p := range ruleTargets(homeDir, clientIDs) {
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil && !os.IsNotExist(err) {
			continue
		}
		content := string(raw)
		if start := strings.Index(content, ruleBeginMarker); start >= 0 {
			if end := strings.Index(content[start:], ruleEndMarker); end >= 0 {
				endPos := start + end + len(ruleEndMarker)
				content = content[:start] + defaultRuleText + content[endPos:]
			} else {
				content = strings.TrimRight(content, "\n") + "\n\n" + defaultRuleText + "\n"
			}
		} else {
			if strings.TrimSpace(content) == "" {
				content = defaultRuleText + "\n"
			} else {
				content = strings.TrimRight(content, "\n") + "\n\n" + defaultRuleText + "\n"
			}
		}
		if err := os.WriteFile(p, []byte(content), 0600); err == nil {
			updated = append(updated, p)
		}
	}
	return updated, nil
}

// RemoveDefaultRules removes only the bounded OJAS instruction block from rule files.
func RemoveDefaultRules(homeDir string) {
	for _, p := range ruleTargets(homeDir, []string{"claude", "antigravity", "gemini", "cursor"}) {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		content := string(raw)
		start := strings.Index(content, ruleBeginMarker)
		if start < 0 {
			continue
		}
		end := strings.Index(content[start:], ruleEndMarker)
		if end < 0 {
			continue
		}
		endPos := start + end + len(ruleEndMarker)
		cleaned := strings.TrimSpace(content[:start] + content[endPos:])
		if cleaned == "" {
			_ = os.Remove(p)
		} else {
			_ = os.WriteFile(p, []byte(cleaned+"\n"), 0600)
		}
	}
}
