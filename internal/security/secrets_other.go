//go:build !windows

package security

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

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
