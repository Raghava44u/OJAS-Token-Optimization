package cmdopt

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/security"
)

const (
	defaultMaxRecoveryEntries = 200
	defaultMaxRecoveryBytes   = 2 * 1024 * 1024
	defaultRecoveryTTL        = 7 * 24 * time.Hour
)

// RecoveryEntry stores bounded, workspace-isolated raw output metadata and text.
type RecoveryEntry struct {
	ID            string    `json:"id"`
	WorkspaceHash string    `json:"workspace_hash"`
	Command       string    `json:"command"`
	ExitCode      int       `json:"exit_code"`
	CreatedAt     time.Time `json:"created_at"`
	Output        string    `json:"output"`
}

// RecoveryStore manages optional local raw-output recovery artifacts.
type RecoveryStore struct {
	Dir        string
	MaxEntries int
	MaxBytes   int
	TTL        time.Duration
}

// NewRecoveryStore creates a bounded recovery store rooted at dir.
func NewRecoveryStore(dir string) *RecoveryStore {
	return &RecoveryStore{
		Dir:        dir,
		MaxEntries: defaultMaxRecoveryEntries,
		MaxBytes:   defaultMaxRecoveryBytes,
		TTL:        defaultRecoveryTTL,
	}
}

func workspaceHash(workDir string) string {
	abs, err := filepath.Abs(workDir)
	if err != nil {
		abs = workDir
	}
	sum := sha256.Sum256([]byte(abs))
	return hex.EncodeToString(sum[:8])
}

// Save stores a redacted, bounded raw output and returns its unique output ID.
func (s *RecoveryStore) Save(workDir, command string, exitCode int, raw string) (string, error) {
	if s == nil || s.Dir == "" || raw == "" {
		return "", nil
	}
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return "", err
	}
	redacted := security.RedactSecrets(raw)
	if s.MaxBytes > 0 && len(redacted) > s.MaxBytes {
		redacted = redacted[:s.MaxBytes] + "\n... [truncated at recovery storage limit]"
	}
	var rnd [6]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return "", err
	}
	id := "out_" + hex.EncodeToString(rnd[:])
	entry := RecoveryEntry{
		ID:            id,
		WorkspaceHash: workspaceHash(workDir),
		Command:       security.RedactSecrets(command),
		ExitCode:      exitCode,
		CreatedAt:     time.Now().UTC(),
		Output:        redacted,
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return "", err
	}
	target, err := security.SafeJoin(s.Dir, id+".json")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(target, b, 0600); err != nil {
		return "", err
	}
	s.prune()
	return id, nil
}

// Recover retrieves raw output for id, enforcing workspace isolation and optional line/error filters.
func (s *RecoveryStore) Recover(id, workDir string, startLine, endLine int, errorsOnly bool) (string, error) {
	if s == nil || s.Dir == "" {
		return "", errors.New("recovery store is not configured")
	}
	cleanID := filepath.Base(strings.TrimSpace(id))
	if !strings.HasPrefix(cleanID, "out_") || strings.Contains(cleanID, "..") {
		return "", errors.New("invalid output id")
	}
	target, err := security.SafeJoin(s.Dir, cleanID+".json")
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(target)
	if err != nil {
		return "", err
	}
	var entry RecoveryEntry
	if err := json.Unmarshal(b, &entry); err != nil {
		return "", err
	}
	if workDir != "" && entry.WorkspaceHash != workspaceHash(workDir) {
		return "", errors.New("access denied: output belongs to a different workspace")
	}
	if s.TTL > 0 && time.Since(entry.CreatedAt) > s.TTL {
		_ = os.Remove(target)
		return "", errors.New("output recovery entry expired")
	}

	out := security.RedactSecrets(entry.Output)
	lines := strings.Split(out, "\n")
	if errorsOnly {
		var errLines []string
		for i, l := range lines {
			if actionableRe.MatchString(l) {
				errLines = append(errLines, fmt.Sprintf("%d: %s", i+1, l))
			}
		}
		if len(errLines) == 0 {
			return "No error or warning lines found in stored output.", nil
		}
		return strings.Join(errLines, "\n"), nil
	}

	if startLine > 0 || endLine > 0 {
		sIdx := max(1, startLine) - 1
		eIdx := len(lines)
		if endLine > 0 && endLine < eIdx {
			eIdx = endLine
		}
		if sIdx >= eIdx {
			return "", fmt.Errorf("line range %d-%d out of bounds (total %d lines)", startLine, endLine, len(lines))
		}
		return strings.Join(lines[sIdx:eIdx], "\n"), nil
	}
	return out, nil
}

func (s *RecoveryStore) prune() {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return
	}
	type fileMeta struct {
		path string
		mod  time.Time
	}
	var list []fileMeta
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		p := filepath.Join(s.Dir, e.Name())
		if s.TTL > 0 && time.Since(info.ModTime()) > s.TTL {
			_ = os.Remove(p)
			continue
		}
		list = append(list, fileMeta{path: p, mod: info.ModTime()})
	}
	if s.MaxEntries > 0 && len(list) > s.MaxEntries {
		sort.Slice(list, func(i, j int) bool { return list[i].mod.Before(list[j].mod) })
		for i := 0; i < len(list)-s.MaxEntries; i++ {
			_ = os.Remove(list[i].path)
		}
	}
}
