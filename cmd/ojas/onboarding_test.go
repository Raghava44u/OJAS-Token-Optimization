package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/onboard"
)

func TestCleanMCPInstallConnectAndReconnect(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "installed", "ojas"+onboard.ExecutableSuffix())
	if err := os.MkdirAll(filepath.Dir(exe), 0700); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-o", exe, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	t.Setenv("OJAS_DATA_DIR", filepath.Join(dir, "state"))
	manager := &onboard.Manager{StateDir: os.Getenv("OJAS_DATA_DIR"), Executable: exe}
	for _, id := range []string{"vscode", "copilot", "cursor", "antigravity", "claude", "gemini"} {
		key := "mcpServers"
		if id == "vscode" {
			key = "servers"
		}
		cfg := filepath.Join(dir, id+".json")
		original := "{\n// existing\n\"" + key + "\": {\"other\": {\"command\": \"keep-this\"}},\n\"model\":\"unchanged\"\n}\n"
		if err := os.WriteFile(cfg, []byte(original), 0600); err != nil {
			t.Fatal(err)
		}
		manager.Clients = append(manager.Clients, onboard.Client{ID: id, Key: key, Path: cfg, Installed: true})
	}
	for _, client := range manager.Clients {
		for _, action := range []string{"connect", "connect", "test", "disconnect", "connect", "disconnect"} {
			status, err := manager.Change(t.Context(), client.ID, action)
			if err != nil {
				t.Fatalf("%s %s: %v", client.ID, action, err)
			}
			if action != "disconnect" && (status.Protocol != "2025-06-18" || len(status.Tools) != 6) {
				t.Fatalf("invalid MCP status: %+v", status)
			}
			contents, _ := os.ReadFile(client.Path)
			if !strings.Contains(string(contents), "\"model\":\"unchanged\"") || !strings.Contains(string(contents), "keep-this") || !strings.Contains(string(contents), "// existing") {
				t.Fatalf("lost config: %s", client.ID)
			}
			expected := 1
			if action == "disconnect" {
				expected = 0
			}
			if strings.Count(string(contents), "\"ojas-layer\"") != expected {
				t.Fatalf("%s contain unexpected number of registrations", client.ID)
			}
		}
	}
	repo := filepath.Join(dir, "repo")
	if err := os.Mkdir(repo, 0700); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(repo, "main.go")
	if err := os.WriteFile(source, []byte("package main\nfunc ExplainArchitecture() string { return \"works\" }\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "mcp")
	cmd.Stdin = strings.NewReader(strings.Join([]string{
		"{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{\"protocolVersion\":\"2025-06-18\"}}",
		"{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}",
		toolRequest(2, "ojas_index_repo", map[string]string{"repo_path": repo}),
		toolRequest(3, "ojas_select_context", map[string]string{"repo_path": repo, "query": "ExplainArchitecture"}),
		toolRequest(4, "ojas_get_analytics", map[string]string{}),
	}, "\n") + "\n")
	stream, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(stream)))
	for id := 1; id <= 4; id++ {
		var reply struct {
			ID     int
			Error  any
			Result struct {
				IsError bool `json:"isError"`
				Content []struct{ Text string }
			}
		}
		if err := decoder.Decode(&reply); err != nil || reply.ID != id || reply.Error != nil || reply.Result.IsError {
			t.Fatalf("invalid tool response %d: %v", id, err)
		}
		if id >= 2 && (len(reply.Result.Content) != 1 || reply.Result.Content[0].Text == "") {
			t.Fatalf("empty tool result %d", id)
		}
	}
}
func toolRequest(id int, name string, args map[string]string) string {
	data, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}})
	return string(data)
}
