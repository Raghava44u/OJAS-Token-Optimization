package onboard

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

type Status struct {
	Client
	State    string   `json:"state"`
	Managed  bool     `json:"managed"`
	Message  string   `json:"message,omitempty"`
	Protocol string   `json:"protocol,omitempty"`
	Tools    []string `json:"tools,omitempty"`
}

type Manager struct {
	StateDir   string
	Executable string
	Clients    []Client
	mu         sync.Mutex
}

func New(stateDir string) (*Manager, error) {
	bin, err := os.Executable()
	if err != nil {
		return nil, err
	}
	bin, err = filepath.EvalSymlinks(bin)
	if err != nil {
		return nil, err
	}
	return &Manager{StateDir: stateDir, Executable: bin, Clients: Discover()}, nil
}

type owned struct{ Path, Entry, Digest string }

func (m *Manager) ownership() (map[string]owned, error) {
	data, err := os.ReadFile(filepath.Join(m.StateDir, "integrations.json"))
	ownership := map[string]owned{}
	if errors.Is(err, os.ErrNotExist) {
		return ownership, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &ownership); err != nil {
		return nil, err
	}
	if ownership == nil {
		return nil, errors.New("invalid integration ownership file")
	}
	return ownership, nil
}
func (m *Manager) save(ownership map[string]owned) error {
	data, err := json.MarshalIndent(ownership, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(m.StateDir, "integrations.json"), data)
}
func digest(value json.RawMessage) string {
	var b bytes.Buffer
	_ = json.Compact(&b, value)
	return fmt.Sprintf("%x", sha256.Sum256(b.Bytes()))
}
func (c Client) entries() (map[string]json.RawMessage, error) {
	if c.ID == "codex" {
		if c.CLI == "" {
			return nil, errors.New("Codex CLI is unavailable")
		}
		return c.codexConfigs()
	}
	doc, err := readConfig(c.Path, c.Key)
	if err != nil {
		return nil, err
	}
	entries := map[string]json.RawMessage{}
	if doc.section != nil {
		for _, f := range doc.members {
			entries[f.key] = doc.clean[f.value:f.end]
		}
	}
	return entries, nil
}
func findEntry(entries map[string]json.RawMessage) (string, json.RawMessage) {
	if value := entries[Name]; value != nil {
		return Name, value
	}
	for key, value := range entries {
		if _, ok := identify(value); ok {
			return key, value
		}
	}
	return "", nil
}
func (m *Manager) Statuses() []Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	ownership, stateErr := m.ownership()
	out := make([]Status, 0, len(m.Clients))
	for _, c := range m.Clients {
		status := Status{Client: c, State: "not detected"}
		if c.Installed || fileExists(c.Path) {
			status.State = "not configured"
			if entries, err := c.entries(); err != nil {
				status.State, status.Message = "configuration unavailable", err.Error()
			} else if key, value := findEntry(entries); value != nil {
				status.State = "configured"
				status.Managed = stateErr == nil && ownership[c.ID] == (owned{c.Path, key, digest(value)})
				if !status.Managed {
					status.Message = "Existing registration is preserved."
				}
			}
		}
		out = append(out, status)
	}
	return out
}
func (m *Manager) Client(id string) (Client, error) {
	for _, c := range m.Clients {
		if c.ID == id {
			return c, nil
		}
	}
	return Client{}, fmt.Errorf("unknown integration %q", id)
}

func (m *Manager) Change(ctx context.Context, id, action string) (Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, err := m.Client(id)
	status := Status{Client: c}
	if err != nil {
		return status, err
	}
	if action != "connect" && action != "disconnect" && action != "test" {
		return status, errors.New("unknown integration action")
	}
	// Serialize writers across the dashboard and CLI.
	if action != "test" {
		if err := os.MkdirAll(m.StateDir, 0700); err != nil {
			return status, err
		}
		lock := filepath.Join(m.StateDir, "integrations.lock")
		if err := os.Mkdir(lock, 0700); err != nil {
			return status, errors.New("integration update is busy. Close other OJAS setup sessions; if a crash left the lock, remove integrations.lock from the OJAS data directory")
		}
		defer os.Remove(lock)
	}
	ownership, err := m.ownership()
	if err != nil {
		return status, err
	}
	entries, err := c.entries()
	if err != nil {
		return status, err
	}
	key, value := findEntry(entries)
	if value != nil {
		status.Managed = ownership[c.ID] == (owned{c.Path, key, digest(value)})
	}
	if action == "disconnect" {
		if !status.Managed {
			return status, errors.New("this registration was not created by this installation or has been edited")
		}
		if err := register(ctx, c, m.Executable, false, value); err != nil {
			return status, err
		}
		delete(ownership, id)
		if err := m.save(ownership); err != nil {
			return status, err
		}
		status.State, status.Managed = "not configured", false
		return status, nil
	}

	if value == nil && action == "connect" {
		if !c.Installed {
			return status, errors.New("client executable or application was not detected")
		}
		if _, _, err := Probe(ctx, m.Executable); err != nil {
			return status, err
		}
		if err := register(ctx, c, m.Executable, true, nil); err != nil {
			return status, err
		}
		entries, err = c.entries()
		if err != nil {
			return status, err
		}
		value = entries[Name]
		path, valid := identify(value)
		if !valid || path != m.Executable {
			return status, errors.New("registration could not be validated")
		}
		ownership[id] = owned{c.Path, Name, digest(value)}
		if err := m.save(ownership); err != nil {
			return status, err
		}
		status.Managed = true
	}
	if value == nil {
		return status, errors.New("OJAS-Layer is not configured for this client")
	}
	if c.ID == "codex" {
		var registration struct {
			Enabled   *bool
			Transport struct{ Type string }
		}
		_ = json.Unmarshal(value, &registration)
		if registration.Enabled != nil && !*registration.Enabled {
			return status, errors.New("Codex has disabled this registration; enable it in Codex to test it")
		}
		if registration.Transport.Type != "" && registration.Transport.Type != "stdio" {
			return status, errors.New("registration uses a different transport and was preserved")
		}
	}
	command, valid := identify(value)
	if !valid {
		return status, errors.New("existing registration is not an OJAS stdio command and was preserved")
	}
	// Never execute commands supplied by unrelated or modified client configuration.
	resolved, err := exec.LookPath(command)
	if err != nil {
		return status, errors.New("configured OJAS executable is unavailable")
	}
	resolved, err = filepath.EvalSymlinks(resolved)
	if err != nil || resolved != m.Executable {
		return status, errors.New("existing registration targets a different executable and was preserved")
	}
	status.Protocol, status.Tools, err = Probe(ctx, m.Executable)
	if err != nil {
		return status, err
	}
	status.State = "MCP handshake verified"
	status.Message = "Validated the configured stdio server. The client may require trust or a reload."
	return status, nil
}

func register(ctx context.Context, c Client, bin string, add bool, expected json.RawMessage) error {
	if c.ID == "codex" {
		args := []string{"mcp", "remove", Name}
		if add {
			args = []string{"mcp", "add", Name, "--", bin, "mcp"}
		}
		// Match the current value again immediately before handing off to Codex.
		entries, err := c.entries()
		if err != nil {
			return err
		}
		_, current := findEntry(entries)
		if !sameEntry(current, expected) {
			return errors.New("Codex configuration changed during setup; retry")
		}
		if err = exec.CommandContext(ctx, c.CLI, args...).Run(); err != nil {
			return fmt.Errorf("Codex could not update the configuration: %w", err)
		}
		return nil
	}
	cfile, err := readConfig(c.Path, c.Key)
	if err != nil {
		return err
	}
	var out []byte
	if add {
		for _, f := range cfile.members {
			if cfile.section == nil {
				break
			}
			if _, ok := identify(cfile.clean[f.value:f.end]); f.key == Name || ok {
				return errors.New("MCP registration changed during setup; retry")
			}
		}
		spec := map[string]any{"command": bin, "args": []string{"mcp"}}
		if c.ID == "vscode" {
			spec["type"] = "stdio"
		} else if c.ID == "copilot" {
			spec["type"] = "local"
		}
		raw, _ := json.Marshal(spec)
		out = cfile.add(c.Key, raw)
	} else {
		f := cfile.entry
		if f == nil || !sameEntry(expected, cfile.clean[f.value:f.end]) {
			return errors.New("MCP registration changed during setup; retry")
		}
		out = cfile.remove()
	}
	parsed, err := parseConfig(out, c.Key)
	if err != nil {
		return fmt.Errorf("validate updated configuration: %w", err)
	}
	if (parsed.entry != nil) != add {
		return errors.New("unexpected generated registration")
	}
	latest, err := readConfig(c.Path, c.Key)
	if err != nil {
		return err
	}
	if !bytes.Equal(latest.raw, cfile.raw) {
		return errors.New("client settings changed during setup; retry")
	}
	target := c.Path
	if resolved, err := filepath.EvalSymlinks(c.Path); err == nil {
		target = resolved
	}
	return atomicWrite(target, out)
}
func sameEntry(a, b json.RawMessage) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && digest(a) == digest(b))
}

var tools = []string{"ojas_index_repo", "ojas_select_context", "ojas_distill_log", "ojas_retrieve_symbol", "ojas_retrieve_log", "ojas_get_analytics"}

// Probe performs the actual stdio handshake with the executable that is being registered.
func Probe(ctx context.Context, bin string) (string, []string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "mcp")
	in, err := cmd.StdinPipe()
	if err != nil {
		return "", nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", nil, err
	}
	if err := cmd.Start(); err != nil {
		return "", nil, err
	}
	defer func() { in.Close(); _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	enc, dec := json.NewEncoder(in), json.NewDecoder(io.LimitReader(out, 2<<20))
	send := func(id int, method string, params any, result any) error {
		request := map[string]any{"jsonrpc": "2.0", "method": method}
		if params != nil {
			request["params"] = params
		}
		if id > 0 {
			request["id"] = id
		}
		if err := enc.Encode(request); err != nil {
			return err
		}
		if id == 0 {
			return nil
		}
		var response struct {
			JSONRPC string
			ID      int
			Error   json.RawMessage
			Result  json.RawMessage
		}
		if err := dec.Decode(&response); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("%s: %w", method, err)
		}
		if response.JSONRPC != "2.0" || response.ID != id || response.Error != nil {
			return fmt.Errorf("%s returned an invalid MCP response", method)
		}
		return json.Unmarshal(response.Result, result)
	}
	var init struct {
		ProtocolVersion string
		ServerInfo      struct{ Name string }
	}
	err = send(1, "initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": Name, "version": "1"}}, &init)
	if err != nil {
		return "", nil, err
	}
	if init.ServerInfo.Name != Name || init.ProtocolVersion != "2025-06-18" {
		return "", nil, errors.New("unexpected or unsupported MCP server identity or protocol")
	}
	if err = send(0, "notifications/initialized", nil, nil); err != nil {
		return "", nil, err
	}
	var ping map[string]any
	if err = send(2, "ping", nil, &ping); err != nil {
		return "", nil, err
	}
	var list struct{ Tools []struct{ Name string } }
	if err = send(3, "tools/list", nil, &list); err != nil {
		return "", nil, err
	}
	seen := map[string]bool{}
	names := []string{}
	for _, tool := range list.Tools {
		seen[tool.Name] = true
		names = append(names, tool.Name)
	}
	for _, name := range tools {
		if !seen[name] {
			return "", nil, fmt.Errorf("MCP server did not advertise %s", name)
		}
	}
	return init.ProtocolVersion, names, nil
}

func InstalledBinary() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		root := os.Getenv("LOCALAPPDATA")
		if !filepath.IsAbs(root) {
			return "", errors.New("LOCALAPPDATA is unavailable")
		}
		return filepath.Join(root, "Programs", "OJAS-Layer", "ojas.exe"), nil
	}
	return filepath.Join(home, ".local", "bin", "ojas"), nil
}

func Install(source string) (string, error) {
	target, err := InstalledBinary()
	if err != nil {
		return "", err
	}
	if source == target {
		return target, nil
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return "", err
	}
	if existing, err := os.ReadFile(target); err == nil {
		if bytes.Equal(existing, data) {
			return target, nil
		}
		return "", errors.New("another executable is already installed at the target path; upgrade with the platform installer")
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := atomicWrite(target, data); err != nil {
		return "", err
	}
	return target, os.Chmod(target, 0755)
}
