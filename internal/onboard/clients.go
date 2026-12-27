package onboard

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const Name = "ojas-layer"

type Client struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Installed bool   `json:"installed"`
	Method    string `json:"method"`
	Key       string `json:"-"`
	CLI       string `json:"-"`
	Next      string `json:"next"`
}

func Discover() []Client {
	userHome, _ := os.UserHomeDir()
	config, _ := os.UserConfigDir()
	join := filepath.Join
	vscode := locate("code", "Visual Studio Code", "Microsoft VS Code")
	cursor := locate("cursor", "Cursor", "Cursor")
	anti := locate("antigravity", "Antigravity", "Antigravity")
	claude := locate("claude", "", "")
	codex := locate("codex", "", "")
	if codex == "" {
		for _, editor := range []string{".vscode", ".vscode-insiders", ".cursor", ".antigravity"} {
			bundles, _ := filepath.Glob(join(userHome, editor, "extensions", "openai.chatgpt-*", "bin", "*", "codex"+ExecutableSuffix()))
			for _, p := range bundles {
				if fileExists(p) && (codex == "" || newerFile(p, codex)) {
					codex = p
				}
			}
		}
	}
	codexDir := envDir("CODEX_HOME", join(userHome, ".codex"))
	claudeDir := envDir("CLAUDE_CONFIG_DIR", userHome)
	antigravity := join(userHome, ".gemini", "config", "mcp_config.json")
	legacy := join(userHome, ".gemini", "antigravity", "mcp_config.json")
	if fileExists(legacy) && !fileExists(antigravity) {
		antigravity = legacy
	}
	return []Client{
		{"vscode", "Visual Studio Code", join(config, "Code", "User", "mcp.json"), vscode != "", "MCP · stdio", "servers", "", "Open MCP: List Servers and start or trust OJAS-Layer when prompted."},
		{"copilot", "GitHub Copilot CLI", join(envDir("COPILOT_HOME", join(userHome, ".copilot")), "mcp-config.json"), locate("copilot", "", "") != "", "MCP · stdio", "mcpServers", "", "Run /mcp in Copilot CLI and review the OJAS-Layer tools."},
		{"cursor", "Cursor", join(userHome, ".cursor", "mcp.json"), cursor != "", "MCP · stdio", "mcpServers", "", "Open Cursor Settings → Tools & MCP. Reload Cursor if the server does not appear."},
		{"antigravity", "Google Antigravity", antigravity, anti != "", "MCP · stdio", "mcpServers", "", "Refresh the MCP Servers panel and approve tool access if prompted."},
		{"codex", "OpenAI Codex", join(codexDir, "config.toml"), codex != "", "MCP · stdio", "", codex, "Open a new Codex session or reload the IDE window if the server does not appear."},
		{"claude", "Claude Code", join(claudeDir, ".claude.json"), claude != "", "MCP · stdio", "mcpServers", "", "Open a new Claude Code session and run /mcp to verify the tools."},
		{"gemini", "Gemini CLI", join(userHome, ".gemini", "settings.json"), locate("gemini", "", "") != "", "MCP · stdio", "mcpServers", "", "Open a new Gemini CLI session and run /mcp."},
	}
}
func envDir(name, fallback string) string {
	if p := os.Getenv(name); filepath.IsAbs(p) {
		return p
	}
	return fallback
}
func ExecutableSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}
func locate(cli, app, windowsDir string) string {
	if p, err := exec.LookPath(cli); err == nil {
		return p
	}
	if app == "" {
		return ""
	}
	userHome, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "darwin":
		for _, dir := range []string{"/Applications", filepath.Join(userHome, "Applications")} {
			p := filepath.Join(dir, app+".app")
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				return p
			}
		}
	case "windows":
		for _, base := range []string{filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs"), os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
			if !filepath.IsAbs(base) {
				continue
			}
			for _, name := range []string{cli, app} {
				p := filepath.Join(base, windowsDir, name+".exe")
				if fileExists(p) {
					return p
				}
			}
		}
	case "linux":
		for _, dir := range []string{"/usr/bin", "/usr/local/bin", "/snap/bin", "/opt/" + cli, filepath.Join(userHome, ".local", "bin")} {
			p := filepath.Join(dir, cli)
			if fileExists(p) {
				return p
			}
		}
	}
	return ""
}
func newerFile(a, b string) bool {
	x, e := os.Stat(a)
	y, f := os.Stat(b)
	return e == nil && f == nil && x.ModTime().After(y.ModTime())
}
func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
func (c Client) codexConfigs() (map[string]json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, c.CLI, "mcp", "list", "--json").Output()
	if err != nil {
		return nil, fmt.Errorf("Codex could not list MCP configuration: %w", err)
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(out, &rows); err != nil {
		return nil, err
	}
	result := map[string]json.RawMessage{}
	for _, row := range rows {
		var x struct{ Name string }
		if err := json.Unmarshal(row, &x); err != nil {
			return nil, err
		}
		result[x.Name] = row
	}
	return result, nil
}
func identify(value json.RawMessage) (command string, ok bool) {
	var spec struct {
		Command   string `json:"command"`
		Transport json.RawMessage
		Args      []string `json:"args"`
	}
	if json.Unmarshal(value, &spec) != nil {
		return "", false
	}
	if spec.Transport != nil {
		return identify(spec.Transport)
	}
	if len(spec.Args) != 1 || spec.Args[0] != "mcp" {
		return "", false
	}
	base := strings.ToLower(filepath.Base(spec.Command))
	return spec.Command, base == "ojas" || base == "ojas.exe"
}
