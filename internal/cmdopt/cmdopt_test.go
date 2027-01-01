package cmdopt

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseAndBypass(t *testing.T) {
	cases := []struct {
		argv   []string
		bypass bool
	}{
		{[]string{"git", "status"}, false},
		{[]string{"git", "status", "--porcelain"}, true},
		{[]string{"go", "test", "./..."}, false},
		{[]string{"go", "test", "-json", "./..."}, false},
		{[]string{"kubectl", "get", "pods", "-o", "json"}, true},
		{[]string{"sh", "-c", "echo hi"}, true},
		{[]string{"vim"}, true},
		{[]string{"git", "rebase", "-i", "HEAD~2"}, true},
		{[]string{"docker", "exec", "-it", "c1", "sh"}, true},
	}
	for _, tc := range cases {
		spec := ParseCommand(tc.argv)
		got, _ := ShouldBypass(spec)
		if got != tc.bypass {
			t.Errorf("ShouldBypass(%v) = %v, want %v", tc.argv, got, tc.bypass)
		}
	}
}

func TestGoTestFilterPreservesFailures(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&sb, "=== RUN   TestPass%d\n--- PASS: TestPass%d (0.00s)\nok  \texample.com/pkg%d\t0.01s\n", i, i, i)
	}
	sb.WriteString("=== RUN   TestPayment\n    pay_test.go:42: expected 1499, got 1500\n--- FAIL: TestPayment (0.01s)\nFAIL\texample.com/pay\t0.02s\n")

	res := ApplyBuiltInFilter(ParseCommand([]string{"go", "test", "./..."}), sb.String(), 1, "")
	if !res.Applied {
		t.Fatal("expected go_test filter to apply")
	}
	if !strings.Contains(res.Output, "TestPayment") || !strings.Contains(res.Output, "pay_test.go:42") {
		t.Fatalf("lost failure details: %s", res.Output)
	}
	if strings.Contains(res.Output, "TestPass15") {
		t.Fatalf("expected passing test chatter removed: %s", res.Output)
	}
}

func TestStructuredJSONPreserved(t *testing.T) {
	raw := "{\n  \"status\": \"ok\",\n  \"items\": [1, 2, 3, 4, 5]\n}"
	res := ApplyBuiltInFilter(ParseCommand([]string{"kubectl", "get", "pods"}), raw, 0, "")
	if res.OutputKind != OutputJSON {
		t.Fatalf("expected OutputJSON, got %s", res.OutputKind)
	}
	if !strings.Contains(res.Output, `"items":[1,2,3,4,5]`) {
		t.Fatalf("JSON schema altered: %s", res.Output)
	}
}

func TestDeduplicateAndSmartTruncatePreservesErrors(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 200; i++ {
		sb.WriteString("[DEBUG] Worker waiting\n")
	}
	sb.WriteString("ERROR: Payment failed at pay.go:73\nExpected: 1499\nActual: 1500\n")
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&sb, "trace line %d\n", i)
	}
	comp := CompressLogOutput(sb.String(), 20)
	if !strings.Contains(comp, "repeated 200 times") {
		t.Fatalf("expected exact repeat count, got:\n%s", comp)
	}
	if !strings.Contains(comp, "ERROR: Payment failed at pay.go:73") {
		t.Fatalf("smart truncate dropped error line:\n%s", comp)
	}
}

func TestDeclarativeTOMLGating(t *testing.T) {
	toml := `
[filter.custom_test]
description = "Custom test filter"
strip_ansi = true
remove_success_details = true
preserve_errors = false
`
	rules, err := ParseTOMLFilters(toml, "project", false)
	if err != nil || len(rules) != 1 {
		t.Fatalf("parse failed: %v", err)
	}
	if rules[0].Trusted {
		t.Fatal("project filter must default to untrusted")
	}
	if !rules[0].PreserveErrors {
		t.Fatal("security policy must force PreserveErrors=true")
	}
	if _, err := ApplyRule(rules[0], "ok"); err == nil {
		t.Fatal("expected error applying untrusted rule")
	}
	rules[0].Trusted = true
	out, err := ApplyRule(rules[0], "ok pkg 0.1s\nERROR: boom at a.go:10")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "ERROR: boom at a.go:10") {
		t.Fatalf("error line stripped: %s", out)
	}
}

func TestRecoveryStoreSecurityAndRanges(t *testing.T) {
	dir := t.TempDir()
	store := NewRecoveryStore(filepath.Join(dir, "recovery"))
	ws1 := filepath.Join(dir, "ws1")
	ws2 := filepath.Join(dir, "ws2")

	id, err := store.Save(ws1, "go test ./...", 1, "line1\nline2 secret sk-proj-1234567890abcdef\nERROR: failed at main.go:9\nline4")
	if err != nil || id == "" {
		t.Fatalf("save failed: %v", err)
	}

	// Workspace isolation
	if _, err := store.Recover(id, ws2, 0, 0, false); err == nil {
		t.Fatal("expected cross-workspace recovery to fail")
	}
	// Path traversal rejection
	if _, err := store.Recover("../etc/passwd", ws1, 0, 0, false); err == nil {
		t.Fatal("expected traversal rejection")
	}
	// Secret redaction + range
	got, err := store.Recover(id, ws1, 2, 3, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "sk-proj-") || !strings.Contains(got, "[REDACTED_SECRET]") {
		t.Fatalf("secret not redacted: %s", got)
	}
	errs, err := store.Recover(id, ws1, 0, 0, true)
	if err != nil || !strings.Contains(errs, "ERROR: failed at main.go:9") {
		t.Fatalf("errors-only recovery failed: %v %s", err, errs)
	}
}

func TestExecuteRunsOnceAndPreservesExitCode(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "runs.txt")
	var script string
	var content string
	if runtime.GOOS == "windows" {
		script = filepath.Join(dir, "once.cmd")
		content = fmt.Sprintf("@echo off\r\necho run>>\"%s\"\r\necho --- PASS: TestA (0.00s)\r\necho --- PASS: TestB (0.00s)\r\necho err_msg 1>&2\r\nexit /b 7\r\n", marker)
	} else {
		script = filepath.Join(dir, "once.sh")
		content = fmt.Sprintf("#!/bin/sh\necho run >> %q\necho '--- PASS: TestA (0.00s)'\necho '--- PASS: TestB (0.00s)'\necho 'err_msg' >&2\nexit 7\n", marker)
	}
	if err := os.WriteFile(script, []byte(content), 0755); err != nil {
		t.Fatal(err)
	}

	res, err := Execute(context.Background(), []string{script}, ExecOptions{
		WorkDir:        dir,
		EnableRecovery: true,
	}, NewRecoveryStore(filepath.Join(dir, "rec")))
	if err != nil {
		t.Fatal(err)
	}
	if res.ExitCode != 7 {
		t.Fatalf("expected exit code 7, got %d", res.ExitCode)
	}
	if !strings.Contains(res.Stderr, "err_msg") {
		t.Fatalf("expected stderr preserved, got %q", res.Stderr)
	}
	b, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(b), "run") != 1 {
		t.Fatalf("expected command to run exactly once, got %q", string(b))
	}
}

func FuzzCompressLogOutput(f *testing.F) {
	f.Add("ok\n")
	f.Add("[DEBUG] waiting\n[DEBUG] waiting\n[DEBUG] waiting\nERROR: fail\n")
	f.Fuzz(func(t *testing.T, raw string) {
		out := CompressLogOutput(raw, 50)
		if len(out) > len(raw) && raw != "" {
			t.Fatalf("compressed output %d > raw %d", len(out), len(raw))
		}
	})
}
