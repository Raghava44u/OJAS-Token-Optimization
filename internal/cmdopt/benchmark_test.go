package cmdopt

import (
	"fmt"
	"strings"
	"testing"
)

func TestSyntheticCommandBenchmarks(t *testing.T) {
	fixtures := []struct {
		name string
		argv []string
		exit int
		raw  func() string
	}{
		{
			name: "go_test_large_pass_with_1_fail",
			argv: []string{"go", "test", "./..."},
			exit: 1,
			raw: func() string {
				var sb strings.Builder
				for i := 0; i < 120; i++ {
					fmt.Fprintf(&sb, "=== RUN   TestUnit%d\n--- PASS: TestUnit%d (0.00s)\nok  \tgithub.com/example/pkg%d\t0.012s\n", i, i, i)
				}
				sb.WriteString("=== RUN   TestCheckout\n    checkout_test.go:73: expected 1499 actual 1500\n--- FAIL: TestCheckout (0.01s)\nFAIL\tgithub.com/example/checkout\t0.03s\n")
				return sb.String()
			},
		},
		{
			name: "git_status_noisy",
			argv: []string{"git", "status"},
			exit: 0,
			raw: func() string {
				var sb strings.Builder
				sb.WriteString("On branch feat/phase4\nChanges to be committed:\n  (use \"git restore --staged <file>...\" to unstage)\n")
				for i := 0; i < 20; i++ {
					fmt.Fprintf(&sb, "\tmodified:   internal/pkg/file_%d.go\n", i)
				}
				sb.WriteString("Untracked files:\n  (use \"git add <file>...\" to include in what will be committed)\n")
				for i := 0; i < 15; i++ {
					fmt.Fprintf(&sb, "\tdocs/note_%d.md\n", i)
				}
				return sb.String()
			},
		},
		{
			name: "docker_logs_repeated",
			argv: []string{"docker", "logs", "app"},
			exit: 1,
			raw: func() string {
				var sb strings.Builder
				for i := 0; i < 250; i++ {
					fmt.Fprintf(&sb, "2026-12-29T10:00:%02dZ [DEBUG] Worker waiting\n", i%60)
				}
				sb.WriteString("2026-12-29T10:05:00Z ERROR: Payment failed at pay.go:73\n")
				return sb.String()
			},
		},
		{
			name: "npm_install_noisy",
			argv: []string{"npm", "install"},
			exit: 0,
			raw: func() string {
				var sb strings.Builder
				for i := 0; i < 80; i++ {
					fmt.Fprintf(&sb, "Downloading package-%d@1.0.0...\n", i)
				}
				sb.WriteString("added 245 packages in 4s\n2 moderate severity vulnerabilities\n")
				return sb.String()
			},
		},
	}

	for _, fx := range fixtures {
		raw := fx.raw()
		res := OptimizeCaptured(ParseCommand(fx.argv), raw, "", fx.exit, ExecOptions{})
		if res.ExitCode != fx.exit {
			t.Fatalf("%s: exit code mismatch", fx.name)
		}
		if res.OptStdoutBytes >= res.RawStdoutBytes {
			t.Fatalf("%s: expected byte reduction, raw=%d opt=%d", fx.name, res.RawStdoutBytes, res.OptStdoutBytes)
		}
		t.Logf("%-32s raw=%6dB opt=%5dB tok_before=%5d tok_after=%4d saved=%.2f%% filter=%s",
			fx.name, res.RawStdoutBytes, res.OptStdoutBytes, res.OriginalTokens, res.OptimizedTokens, res.ReductionPercent, res.FilterUsed)
	}
}

func BenchmarkGoTestFilter(b *testing.B) {
	var sb strings.Builder
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&sb, "=== RUN   TestPass%d\n--- PASS: TestPass%d (0.00s)\n", i, i)
	}
	sb.WriteString("--- FAIL: TestFail (0.01s)\n    a_test.go:10: boom\n")
	raw := sb.String()
	spec := ParseCommand([]string{"go", "test", "./..."})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = OptimizeCaptured(spec, raw, "", 1, ExecOptions{})
	}
}
