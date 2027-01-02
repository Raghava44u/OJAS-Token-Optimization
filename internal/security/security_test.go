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
	raw := "key=sk-ant-api03-1234567890abcdef123456 and openai=sk-proj-abcdefghijklmnop1234 gh=github_pat_11ABCDEFG01234567890123456789 slack=xoxb-1234567890-abcdef xai=xai-abcdefghijklmnop stripe=sk_live_1234567890abcdefghij hf=hf_1234567890abcdefghij jwt=eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.signature12345678 Authorization: Bearer my.secret.jwt"
	redacted := RedactSecrets(raw)
	for _, leaked := range []string{"1234567890", "abcdefghijklmnop", "github_pat_11ABCDEFG", "xoxb-1234567890", "xai-abcdefghijklmnop", "sk_live_1234567890", "hf_1234567890", "signature12345678", "my.secret.jwt"} {
		if strings.Contains(redacted, leaked) {
			t.Fatalf("secret was not redacted (%s): %s", leaked, redacted)
		}
	}
}
