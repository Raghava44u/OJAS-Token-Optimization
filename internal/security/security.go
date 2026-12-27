package security

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var ErrPathTraversal = errors.New("path escapes repository root")

// SafeJoin resolves relPath inside rootDir and rejects any path traversal or symlink escape.
func SafeJoin(rootDir, relPath string) (string, error) {
	if rootDir == "" {
		return "", errors.New("root directory is required")
	}
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return "", err
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		realRoot = absRoot
	}

	cleaned := filepath.Clean(relPath)
	if filepath.IsAbs(cleaned) {
		// Allow only if it already resides inside realRoot
		absTarget := cleaned
		realTarget, err := filepath.EvalSymlinks(absTarget)
		if err != nil {
			realTarget = absTarget
		}
		if !isWithinRoot(realRoot, realTarget) {
			return "", fmt.Errorf("%w: %s", ErrPathTraversal, relPath)
		}
		return realTarget, nil
	}

	joined := filepath.Join(realRoot, cleaned)
	realTarget, err := filepath.EvalSymlinks(joined)
	if err != nil {
		// File may not exist yet; check lexical containment
		if !isWithinRoot(realRoot, joined) {
			return "", fmt.Errorf("%w: %s", ErrPathTraversal, relPath)
		}
		return joined, nil
	}
	if !isWithinRoot(realRoot, realTarget) {
		return "", fmt.Errorf("%w: %s", ErrPathTraversal, relPath)
	}
	return realTarget, nil
}

func isWithinRoot(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != ".."
}

var sanitizeNameRe = regexp.MustCompile(`[^A-Za-z0-9._-]`)

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`sk-ant-[A-Za-z0-9\-_]{12,}`),
	regexp.MustCompile(`sk-proj-[A-Za-z0-9\-_]{12,}`),
	regexp.MustCompile(`sk-[A-Za-z0-9\-_]{20,}`),
	regexp.MustCompile(`AIza[0-9A-Za-z\-_]{20,}`),
	regexp.MustCompile(`ghp_[0-9A-Za-z]{20,}`),
	regexp.MustCompile(`github_pat_[0-9A-Za-z_]{20,}`),
	regexp.MustCompile(`xox[baprs]-[0-9A-Za-z\-]{10,}`),
	regexp.MustCompile(`xai-[0-9A-Za-z\-_]{16,}`),
	regexp.MustCompile(`AKIA[0-9A-Z]{16}`),
	regexp.MustCompile(`(?i)(authorization:\s*bearer\s+)[A-Za-z0-9\.\-_]+`),
	regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`),
}

// RedactSecrets masks API keys, tokens, and private keys before logging or transmission.
func RedactSecrets(input string) string {
	out := input
	for _, re := range secretPatterns {
		if strings.Contains(re.String(), "authorization:") {
			out = re.ReplaceAllString(out, "${1}[REDACTED_TOKEN]")
		} else {
			out = re.ReplaceAllString(out, "[REDACTED_SECRET]")
		}
	}
	return out
}

// GenerateGatewayToken creates a cryptographically random 32-byte hex token for local gateway auth.
func GenerateGatewayToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "ojas_" + hex.EncodeToString(b), nil
}

// StoreSecret saves a provider API key using OS-native secure storage where available.
func StoreSecret(service, account, secret string) error {
	switch runtime.GOOS {
	case "darwin":
		cmd := exec.Command("security", "add-generic-password", "-U", "-s", service, "-a", account, "-w", secret)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("macOS keychain error: %v (%s)", err, strings.TrimSpace(string(out)))
		}
		return nil
	case "linux":
		if _, err := exec.LookPath("secret-tool"); err == nil {
			cmd := exec.Command("secret-tool", "store", "--label="+service, "service", service, "account", account)
			cmd.Stdin = strings.NewReader(secret)
			if out, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("secret-tool error: %v (%s)", err, strings.TrimSpace(string(out)))
			}
			return nil
		}
	}
	return storeLocalLockedSecret(service, account, secret)
}

// LoadSecret retrieves a provider API key from OS-native secure storage or env fallback.
func LoadSecret(service, account string) (string, error) {
	switch runtime.GOOS {
	case "darwin":
		cmd := exec.Command("security", "find-generic-password", "-s", service, "-a", account, "-w")
		if out, err := cmd.Output(); err == nil {
			return strings.TrimSpace(string(out)), nil
		}
	case "linux":
		if _, err := exec.LookPath("secret-tool"); err == nil {
			cmd := exec.Command("secret-tool", "lookup", "service", service, "account", account)
			if out, err := cmd.Output(); err == nil {
				return strings.TrimSpace(string(out)), nil
			}
		}
	}
	return loadLocalLockedSecret(service, account)
}

func secretsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".ojas", "secrets")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	return dir, nil
}

func storeLocalLockedSecret(service, account, secret string) error {
	dir, err := secretsDir()
	if err != nil {
		return err
	}
	p := filepath.Join(dir, fmt.Sprintf("%s_%s.key", sanitizeName(service), sanitizeName(account)))
	return os.WriteFile(p, []byte(secret), 0600)
}

func loadLocalLockedSecret(service, account string) (string, error) {
	dir, err := secretsDir()
	if err != nil {
		return "", err
	}
	p := filepath.Join(dir, fmt.Sprintf("%s_%s.key", sanitizeName(service), sanitizeName(account)))
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

func sanitizeName(s string) string {
	return sanitizeNameRe.ReplaceAllString(s, "_")
}
