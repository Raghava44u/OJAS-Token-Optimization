package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFirstPromptOnlyBannerAndCostEstimate(t *testing.T) {
	home := t.TempDir()
	_ = os.WriteFile(filepath.Join(home, "config.json"), []byte(`{"input_cost_per_million": 3.0}`), 0600)
	eng, err := New(home)
	if err != nil {
		t.Fatal(err)
	}
	b1 := eng.FormatSummaryBanner(10000, 1000, 9000, 90.0)
	if !strings.Contains(b1, "[OJAS Session Start]") || !strings.Contains(b1, "Baseline: 10000") || !strings.Contains(b1, "Est. cost saved: $0.0270") {
		t.Fatalf("unexpected Turn 1 banner: %s", b1)
	}
	b2 := eng.FormatSummaryBanner(5000, 500, 4500, 90.0)
	if strings.Contains(b2, "Baseline:") || !strings.HasPrefix(b2, "[OJAS] Saved: 4500 tok") || !strings.Contains(b2, "Est. cost saved: $0.0135") {
		t.Fatalf("unexpected Turn 2+ banner: %s", b2)
	}
}
