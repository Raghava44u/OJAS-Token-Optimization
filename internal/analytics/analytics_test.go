package analytics

import "testing"

func TestEstimateBasis(t *testing.T) {
	for model, want := range map[string]string{"gpt-4o": "o200k_base", "gpt-4": "cl100k_base", "unknown": "heuristic"} {
		a, b, name := EstimatePair(model, "hello world", "hello")
		if name != want || a <= b || b <= 0 {
			t.Errorf("%s: %s %d %d", model, name, a, b)
		}
	}
	s, err := NewStore(t.TempDir() + "/usage")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Record(RequestRecord{EstimatedBaselineIn: 100, OptimizedIn: 60, ProviderReportedIn: 85}); err != nil {
		t.Fatal(err)
	}
	sum, err := s.Summarize()
	if err != nil || sum.TotalTokensSaved != 40 || sum.ProviderReportedIn != 85 || sum.TotalOptimizedTokens != 60 {
		t.Fatal(sum, err)
	}
}
