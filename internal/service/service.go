package service

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
)

const Address = "127.0.0.1:4242"
const URL = "http://" + Address
const control = "/_ojas/managed"

type Status struct {
	Running bool   `json:"running"`
	URL     string `json:"url"`
	Managed bool   `json:"managed"`
}

type Manager struct{ Dir, Executable string }

func (m Manager) tokenPath() string { return filepath.Join(m.Dir, "service.token") }

var localClient = &http.Client{Timeout: 750 * time.Millisecond, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (m Manager) request(method, path string, token []byte) (*http.Response, error) {
	req, err := http.NewRequest(method, URL+path, nil)
	if err != nil {
		return nil, err
	}
	if len(token) > 0 {
		req.Header.Set("Authorization", "Bearer "+string(token))
	}
	return localClient.Do(req)
}

func (m Manager) Status() Status {
	stat := Status{URL: URL}
	response, err := m.request("GET", "/api/health", nil)
	if err != nil {
		return stat
	}
	var health struct {
		Status  string
		Product string
	}
	err = json.NewDecoder(response.Body).Decode(&health)
	response.Body.Close()
	stat.Running = response.StatusCode == 200 && err == nil && health.Product == "OJAS-Layer" && health.Status == "ok"
	if !stat.Running {
		return stat
	}
	token, err := os.ReadFile(m.tokenPath())
	if err != nil {
		return stat
	}
	response, err = m.request("GET", control, token)
	if err == nil {
		stat.Managed = response.StatusCode == 204
		response.Body.Close()
	}
	return stat
}

func (m Manager) Start() error {
	if status := m.Status(); status.Running {
		if !status.Managed {
			return errors.New("an unmanaged OJAS process is already running on " + Address + "; stop it from its original terminal before starting the managed service")
		}
		return nil
	}
	if err := os.MkdirAll(m.Dir, 0700); err != nil {
		return err
	}
	logfile, err := os.OpenFile(filepath.Join(m.Dir, "service.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer logfile.Close()
	child := exec.Command(m.Executable, "serve", "--managed")
	detach(child)
	child.Stdout, child.Stderr = logfile, logfile
	if err := child.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- child.Wait() }()
	deadline := time.Now().Add(8 * time.Second)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for range ticker.C {
		if m.Status().Managed {
			return nil
		}
		select {
		case err := <-done:
			return fmt.Errorf("OJAS service exited during startup (%v); see %s", err, logfile.Name())
		default:
		}
		if time.Now().After(deadline) {
			_ = child.Process.Kill()
			return fmt.Errorf("OJAS service did not become healthy; see %s", logfile.Name())
		}
	}
	return nil
}

func (m Manager) Stop() error {
	stat := m.Status()
	if !stat.Running {
		return nil
	}
	if !stat.Managed {
		return errors.New("an unmanaged OJAS process is listening; stop it from its original terminal")
	}
	token, err := os.ReadFile(m.tokenPath())
	if err != nil {
		return err
	}
	response, err := m.request("POST", control, token)
	if err != nil {
		return err
	}
	response.Body.Close()
	if response.StatusCode != 204 {
		return errors.New("the managed OJAS service rejected shutdown")
	}
	for i := 0; i < 80; i++ {
		if !m.Status().Running {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("service is still draining requests")
}

func (m Manager) Serve(addr string, handler http.Handler, managed bool) error {
	if managed && addr != Address {
		return errors.New("managed service must use " + Address)
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, stopSignals()...)
	defer signal.Stop(shutdown)
	if managed {
		var secret [32]byte
		if _, err := rand.Read(secret[:]); err != nil {
			return err
		}
		token := hex.EncodeToString(secret[:])
		if err := os.WriteFile(m.tokenPath(), []byte(token), 0600); err != nil {
			return err
		}
		app := handler
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != control {
				app.ServeHTTP(w, r)
				return
			}
			got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			if r.Host != Address || r.Header.Get("Origin") != "" || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
				http.NotFound(w, r)
				return
			}
			switch r.Method {
			case http.MethodGet:
				w.WriteHeader(204)
			case http.MethodPost:
				w.WriteHeader(204)
				select {
				case shutdown <- os.Interrupt:
				default:
				}
			default:
				w.WriteHeader(405)
			}
		})
	}
	srv := http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	stopped := make(chan error, 1)
	go func() {
		<-shutdown
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			_ = srv.Close()
			stopped <- err
			return
		}
		stopped <- nil
	}()
	if err := srv.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		select {
		case shutdown <- os.Interrupt:
		default:
		}
		return err
	}
	return <-stopped
}
