package server

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"
)

func loopback(addr string) bool {
	addr = strings.Trim(addr, "[]")
	ip := net.ParseIP(addr)
	return ip != nil && ip.IsLoopback()
}

// Integrations can change user configuration files. Restrict access to local
// browser requests from the dashboard origin and do not attach CORS headers.
func (s *AppServer) handleIntegrations(w http.ResponseWriter, r *http.Request) {
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	host, _, hostErr := net.SplitHostPort(r.Host)
	if hostErr != nil {
		host = r.Host
	}
	origin := r.Header.Get("Origin")
	if err != nil || !loopback(remote) || (host != "localhost" && !loopback(host)) ||
		(origin != "" && origin != "http://"+r.Host && origin != "https://"+r.Host) {
		http.Error(w, "Local dashboard access required", http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if s.onboarding == nil {
		http.Error(w, "Integrations are unavailable", http.StatusServiceUnavailable)
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, s.onboarding.Statuses())
	case http.MethodPost:
		if origin == "" || r.Header.Get("X-OJAS-Dashboard") != "1" {
			http.Error(w, "Use the OJAS dashboard or CLI to manage integrations", http.StatusForbidden)
			return
		}
		var in struct{ Client, Action string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			writeJSON(w, 400, map[string]string{"error": "Invalid integration request"})
			return
		}
		status, err := s.onboarding.Change(r.Context(), in.Client, in.Action)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, status)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", 405)
	}
}
