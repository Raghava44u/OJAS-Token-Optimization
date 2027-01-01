package router

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/engine"
)

func TestUnifiedRouterCombinedNoDoubleCompression(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	if err := os.MkdirAll(repo, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "pay.go"), []byte("package pay\nfunc CalculatePayment() int { return 1500 }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	var script string
	var scriptContent string
	if runtime.GOOS == "windows" {
		script = filepath.Join(dir, "test.cmd")
		scriptContent = "@echo off\r\necho [DEBUG] waiting\r\necho [DEBUG] waiting\r\necho [DEBUG] waiting\r\necho [DEBUG] waiting\r\necho ERROR: payment failed\r\nexit /b 1\r\n"
	} else {
		script = filepath.Join(dir, "test.sh")
		scriptContent = "#!/bin/sh\necho '[DEBUG] waiting'\necho '[DEBUG] waiting'\necho '[DEBUG] waiting'\necho '[DEBUG] waiting'\necho 'ERROR: payment failed'\nexit 1\n"
	}
	if err := os.WriteFile(script, []byte(scriptContent), 0755); err != nil {
		t.Fatal(err)
	}

	eng, err := engine.New(filepath.Join(dir, "ojas_home"))
	if err != nil {
		t.Fatal(err)
	}
	r := New(eng)
	res, err := r.Route(context.Background(), Request{
		TaskID:         "task-1",
		RepoPath:       repo,
		Query:          "Fix CalculatePayment",
		Command:        []string{script},
		RawLog:         "duplicate raw log should not be double-distilled",
		Environment:    "test",
		EnableRecovery: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.EnginesUsed) != 2 {
		t.Fatalf("expected both engines used, got %v", res.EnginesUsed)
	}
	if res.RepoResult.DistilledLog != "" {
		t.Fatalf("expected no double log distillation when command engine ran, got %q", res.RepoResult.DistilledLog)
	}
	if !strings.Contains(res.CombinedText, "ERROR: payment failed") || !strings.Contains(res.CombinedText, "CalculatePayment") {
		t.Fatalf("missing combined context:\n%s", res.CombinedText)
	}

	cmdSum, err := eng.Analytics.SummarizeCommands()
	if err != nil || cmdSum.TotalProcessed != 1 {
		t.Fatalf("expected 1 command recorded, got %+v err=%v", cmdSum, err)
	}
	taskSum, err := eng.Analytics.SummarizeTasks()
	if err != nil || taskSum.TotalTasks != 1 {
		t.Fatalf("expected 1 task recorded, got %+v err=%v", taskSum, err)
	}
}
