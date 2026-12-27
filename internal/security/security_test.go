package security

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestSafeJoinPreventsTraversal(t *testing.T) {
	root := t.TempDir()
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		realRoot = root
	}
	if _, err := SafeJoin(root, "../../etc/passwd"); !errors.Is(err, ErrPathTraversal) {
		t.Fatalf("expected ErrPathTraversal, got %v", err)
	}
	p, err := SafeJoin(root, "src/app.ts")
	if err != nil || !strings.HasPrefix(p, realRoot) {
		t.Fatalf("expected valid path inside root %q, got %q err=%v", realRoot, p, err)
	}
}

func TestRedactSecrets(t *testing.T) {
	raw := "key=sk-ant-api03-1234567890abcdef123456 and openai=sk-proj-abcdefghijklmnop1234"
	redacted := RedactSecrets(raw)
	if strings.Contains(redacted, "1234567890") || strings.Contains(redacted, "abcdefghijklmnop") {
		t.Fatalf("secret was not redacted: %s", redacted)
	}
}
