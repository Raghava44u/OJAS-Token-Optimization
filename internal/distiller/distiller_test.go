package distiller

import (
	"strings"
	"testing"
)

func TestDistillRemovesNoiseAndKeepsErrors(t *testing.T) {
	raw := "\x1b[90m[pretest] Loading config...\x1b[39m\n" +
		"\x1b[32m✔\x1b[39m validateStock passes (1.1ms)\n" +
		"\x1b[31m✖\x1b[39m applyCoupon fails (0.8ms)\n" +
		"  AssertionError [ERR_ASSERTION]: Expected integer, got 1499.5\n" +
		"      at TestContext (tests/checkout.test.js:29:10)\n" +
		"      at Test.run (node:internal/test_runner/test:1432:25)\n" +
		"[telemetry] heap_used=24.1MB\n" +
		"npm ERR! A complete log can be found in /tmp/debug.log\n"

	res := Distill(raw)
	if strings.Contains(res.Distilled, "[pretest]") || strings.Contains(res.Distilled, "[telemetry]") {
		t.Fatalf("noise was not stripped: %s", res.Distilled)
	}
	if strings.Contains(res.Distilled, "node:internal/") {
		t.Fatalf("internal stack frame was not stripped: %s", res.Distilled)
	}
	if !strings.Contains(res.Distilled, "1499.5") || !strings.Contains(res.Distilled, "tests/checkout.test.js:29") {
		t.Fatalf("essential error signal lost: %s", res.Distilled)
	}
}

func TestCompactRepeatsCommonLogLevels(t *testing.T) {
	raw := strings.Repeat("INFO polling queue empty\n", 40) + "FAIL checkout.go:73 timeout\n"
	out := CompactRepeats(raw)
	if !strings.Contains(out, "preceding line occurred 40 times total") || !strings.Contains(out, "FAIL checkout.go:73 timeout") {
		t.Fatalf("expected repeat compaction on INFO lines, got: %s", out)
	}
	src := strings.Repeat("const x = 1;\n", 40)
	if CompactRepeats(src) != src {
		t.Fatalf("CompactRepeats must not alter source code")
	}
}
