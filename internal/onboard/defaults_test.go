package onboard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallAndRemoveHooksAndRules(t *testing.T) {
	home := t.TempDir()

	// Seed pre-existing user hook and markdown content to verify preservation.
	claudeDir := filepath.Join(home, ".claude")
	_ = os.MkdirAll(claudeDir, 0755)
	_ = os.WriteFile(filepath.Join(claudeDir, "settings.json"), []byte(`{"theme":"dark","hooks":{"PostToolUse":[{"matcher":"Custom","hooks":[]}]}}`), 0600)
	_ = os.WriteFile(filepath.Join(claudeDir, "CLAUDE.md"), []byte("# My Custom Rules\nKeep code simple.\n"), 0600)

	hooked, err := InstallUserHooks(home, "/usr/local/bin/ojas", []string{"antigravity", "cursor", "claude"})
	if err != nil || len(hooked) != 3 {
		t.Fatalf("expected 3 hooks installed, got %v err=%v", hooked, err)
	}
	// Re-running must be idempotent.
	hooked2, _ := InstallUserHooks(home, "/usr/local/bin/ojas", []string{"cursor", "claude"})
	if !strings.Contains(hooked2[0], "already configured") || !strings.Contains(hooked2[1], "already configured") {
		t.Fatalf("expected idempotent hook setup, got %v", hooked2)
	}

	rules, err := InstallDefaultRules(home, []string{"claude", "antigravity", "cursor"})
	if err != nil || len(rules) != 3 {
		t.Fatalf("expected 3 rule files updated, got %v err=%v", rules, err)
	}
	claudeMD, _ := os.ReadFile(filepath.Join(claudeDir, "CLAUDE.md"))
	if !strings.Contains(string(claudeMD), "Keep code simple.") || !strings.Contains(string(claudeMD), ruleBeginMarker) {
		t.Fatalf("CLAUDE.md lost existing content or missing marker: %s", claudeMD)
	}

	// Uninstall must remove only OJAS entries and keep user content intact.
	RemoveUserHooks(home)
	RemoveDefaultRules(home)

	settings, _ := os.ReadFile(filepath.Join(claudeDir, "settings.json"))
	if !strings.Contains(string(settings), "Custom") || !strings.Contains(string(settings), "dark") || strings.Contains(string(settings), "ojas hook claude") {
		t.Fatalf("unexpected settings after removal: %s", settings)
	}
	claudeAfter, _ := os.ReadFile(filepath.Join(claudeDir, "CLAUDE.md"))
	if !strings.Contains(string(claudeAfter), "Keep code simple.") || strings.Contains(string(claudeAfter), ruleBeginMarker) {
		t.Fatalf("unexpected CLAUDE.md after removal: %s", claudeAfter)
	}
}
