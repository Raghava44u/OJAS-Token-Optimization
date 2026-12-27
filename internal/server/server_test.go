package server

import (
	"embed"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/engine"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/gateway"
)

func TestCORSLoopbackOnlyAndValidation(t *testing.T) {
	eng, err := engine.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := New(eng, gateway.New(eng, gateway.Config{}), embed.FS{})
	h := srv.Handler()

	// Untrusted cross-origin request must be blocked with 403.
	req := httptest.NewRequest(http.MethodPost, "/api/security/clear", strings.NewReader(`{"target":"all"}`))
	req.Header.Set("Origin", "https://evil.example.com")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for untrusted origin, got %d", rr.Code)
	}

	// Loopback origin must be allowed.
	req2 := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req2.Header.Set("Origin", "http://127.0.0.1:4242")
	rr2 := httptest.NewRecorder()
	h.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusOK || rr2.Header().Get("Access-Control-Allow-Origin") != "http://127.0.0.1:4242" {
		t.Fatalf("expected loopback CORS allowed, got %d header=%q", rr2.Code, rr2.Header().Get("Access-Control-Allow-Origin"))
	}

	// Invalid clear target must return 400.
	req3 := httptest.NewRequest(http.MethodPost, "/api/security/clear", strings.NewReader(`{"target":"bogus"}`))
	rr3 := httptest.NewRecorder()
	h.ServeHTTP(rr3, req3)
	if rr3.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid clear target, got %d", rr3.Code)
	}

	// Unsupported method on /api/providers must return 405.
	req4 := httptest.NewRequest(http.MethodDelete, "/api/providers", nil)
	rr4 := httptest.NewRecorder()
	h.ServeHTTP(rr4, req4)
	if rr4.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on DELETE /api/providers, got %d", rr4.Code)
	}
}
