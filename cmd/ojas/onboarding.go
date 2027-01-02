package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/onboard"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/service"
)

func onboarding(command string, args []string, manager *onboard.Manager) (bool, error) {
	ctx := context.Background()
	gateway := service.Manager{Dir: manager.StateDir, Executable: manager.Executable}
	switch command {
	case "install":
		bin, err := onboard.Install(manager.Executable)
		if err != nil {
			return true, err
		}
		fmt.Println("Installed:", bin)
		manager.Executable = bin
		if err := setup(ctx, args, manager); err != nil {
			return true, err
		}
		return true, nil
	case "setup":
		return true, setup(ctx, args, manager)
	case "init":
		return true, initRepoCopilotHook(args)
	case "connect", "disconnect":
		if len(args) == 0 {
			return true, errors.New("select a client with ojas setup or pass a client ID")
		}
		return true, change(ctx, manager, args, command)
	case "status":
		return true, printJSON(map[string]any{"integrations": manager.Statuses(), "gateway": gateway.Status()})
	case "doctor":
		version, tools, err := onboard.Probe(ctx, manager.Executable)
		if err != nil {
			return true, err
		}
		return true, printJSON(map[string]any{"protocol": version, "tools": tools, "integrations": manager.Statuses(), "gateway": gateway.Status()})
	case "start", "restart":
		if command == "restart" {
			if err := gateway.Stop(); err != nil {
				return true, err
			}
		}
		if err := gateway.Start(); err != nil {
			return true, err
		}
		fmt.Println(service.URL)
		return true, nil
	case "stop":
		return true, gateway.Stop()
	case "desktop":
		if err := gateway.Start(); err != nil {
			return true, err
		}
		return true, openDashboard(service.URL + "/#integrations")
	case "uninstall":
		if err := gateway.Stop(); err != nil {
			return true, err
		}
		var ids []string
		for _, s := range manager.Statuses() {
			if s.Managed {
				ids = append(ids, s.ID)
			}
		}
		if err := change(ctx, manager, ids, "disconnect"); err != nil {
			return true, err
		}
		if home, err := os.UserHomeDir(); err == nil {
			onboard.RemoveUserHooks(home)
			onboard.RemoveDefaultRules(home)
		}
		fmt.Println("Managed registrations, user hooks, and default rules removed. Package uninstallers remove the application binaries. Local indexes and analytics remain available for reinstall.")
		return true, nil
	default:
		return false, nil
	}
}

func initRepoCopilotHook(args []string) error {
	dir := "."
	force := false
	for _, a := range args {
		if a == "--force" || a == "-f" {
			force = true
		} else if !strings.HasPrefix(a, "-") {
			dir = a
		}
	}
	target := dir + "/.github/hooks/ojas.json"
	if runtime.GOOS == "windows" {
		target = dir + `\.github\hooks\ojas.json`
	}
	if _, err := os.Stat(target); err == nil && !force {
		fmt.Printf("Already exists: %s (use --force to overwrite)\n", target)
		return nil
	}
	hookDir := dir + "/.github/hooks"
	if runtime.GOOS == "windows" {
		hookDir = dir + `\.github\hooks`
	}
	if err := os.MkdirAll(hookDir, 0755); err != nil {
		return err
	}
	payload := "{\n  \"version\": 1,\n  \"hooks\": {\n    \"postToolUse\": [\n      { \"type\": \"command\", \"bash\": \"ojas hook copilot\", \"powershell\": \"ojas hook copilot\", \"timeoutSec\": 5 }\n    ]\n  }\n}\n"
	if err := os.WriteFile(target, []byte(payload), 0644); err != nil {
		return err
	}
	fmt.Printf("Created repo hook: %s\n", target)
	return nil
}

func setup(ctx context.Context, args []string, manager *onboard.Manager) error {
	autoConfirm := false
	installHooks := true
	installRules := true
	var explicit []string
	for _, a := range args {
		switch a {
		case "--yes", "-y":
			autoConfirm = true
		case "--no-hooks":
			installHooks = false
		case "--no-rules":
			installRules = false
		default:
			explicit = append(explicit, a)
		}
	}
	connectAndEnhance := func(ids []string) error {
		err := change(ctx, manager, ids, "connect")
		if home, hErr := os.UserHomeDir(); hErr == nil && len(ids) > 0 {
			if installHooks {
				if hooked, _ := onboard.InstallUserHooks(home, manager.Executable, ids); len(hooked) > 0 {
					fmt.Println("Auto-installed hooks:")
					for _, h := range hooked {
						fmt.Println("  " + h)
					}
				}
			}
			if installRules {
				if rules, _ := onboard.InstallDefaultRules(home, ids); len(rules) > 0 {
					fmt.Println("Installed default agent rules:")
					for _, r := range rules {
						fmt.Println("  " + r)
					}
				}
			}
		}
		return err
	}
	if len(explicit) > 0 {
		return connectAndEnhance(explicit)
	}
	var detected []string
	fmt.Println("Detected MCP-compatible applications:")
	for _, client := range manager.Clients {
		if client.Installed {
			fmt.Printf("  %-13s %s\n", client.ID, client.Name)
			detected = append(detected, client.ID)
		}
	}
	if len(detected) == 0 {
		fmt.Println("No supported local clients detected.")
		fmt.Println("You can still connect manually with: ojas connect <client_id>")
		fmt.Println("Supported IDs: vscode, copilot, cursor, antigravity, codex, claude, gemini")
		return nil
	}
	if autoConfirm {
		return connectAndEnhance(detected)
	}
	fmt.Printf("\nConnect all detected [%s]?\n", strings.Join(detected, " "))
	fmt.Print("Press Enter or type 'y' to confirm, enter client IDs (e.g. vscode cursor), or 'n' to skip: ")
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	choice := strings.TrimSpace(line)
	lower := strings.ToLower(choice)
	switch lower {
	case "", "y", "yes", "all":
		return connectAndEnhance(detected)
	case "n", "no", "q", "quit", "skip":
		fmt.Println("Setup skipped. No client configurations were modified.")
		return nil
	default:
		return connectAndEnhance(strings.Fields(choice))
	}
}
func change(ctx context.Context, manager *onboard.Manager, ids []string, action string) error {
	var failures []error
	for _, id := range ids {
		report, err := manager.Change(ctx, id, action)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", id, err))
			continue
		}
		fmt.Printf("%s: %s\n", report.Name, report.State)
		if report.Protocol != "" {
			fmt.Printf("  Protocol %s · %d tools\n  %s\n", report.Protocol, len(report.Tools), report.Next)
		}
	}
	return errors.Join(failures...)
}
func printJSON(v any) error {
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	return out.Encode(v)
}
func openDashboard(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("could not open the dashboard; open %s: %w", url, err)
	}
	return nil
}
