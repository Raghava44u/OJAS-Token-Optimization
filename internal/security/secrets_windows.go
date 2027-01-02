//go:build windows

package security

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	crypt32              = syscall.NewLazyDLL("crypt32.dll")
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procCryptProtectData = crypt32.NewProc("CryptProtectData")
	procCryptUnprotect   = crypt32.NewProc("CryptUnprotectData")
	procLocalFree        = kernel32.NewProc("LocalFree")
)

type dataBlob struct {
	cbData uint32
	pbData *byte
}

func bytesToBlob(b []byte) dataBlob {
	if len(b) == 0 {
		return dataBlob{}
	}
	return dataBlob{cbData: uint32(len(b)), pbData: &b[0]}
}

func blobToBytes(b dataBlob) []byte {
	if b.cbData == 0 || b.pbData == nil {
		return nil
	}
	out := make([]byte, b.cbData)
	copy(out, unsafe.Slice(b.pbData, b.cbData))
	return out
}

func dpapiProtect(plain []byte) ([]byte, error) {
	in := bytesToBlob(plain)
	var out dataBlob
	r, _, err := procCryptProtectData.Call(
		uintptr(unsafe.Pointer(&in)),
		0, 0, 0, 0,
		0x1, // CRYPTPROTECT_UI_FORBIDDEN
		uintptr(unsafe.Pointer(&out)),
	)
	if r == 0 {
		return nil, err
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	return blobToBytes(out), nil
}

func dpapiUnprotect(cipher []byte) ([]byte, error) {
	in := bytesToBlob(cipher)
	var out dataBlob
	r, _, err := procCryptUnprotect.Call(
		uintptr(unsafe.Pointer(&in)),
		0, 0, 0, 0,
		0x1, // CRYPTPROTECT_UI_FORBIDDEN
		uintptr(unsafe.Pointer(&out)),
	)
	if r == 0 {
		return nil, err
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	return blobToBytes(out), nil
}

func storeLocalLockedSecret(service, account, secret string) error {
	dir, err := secretsDir()
	if err != nil {
		return err
	}
	enc, err := dpapiProtect([]byte(secret))
	if err != nil {
		return err
	}
	p := filepath.Join(dir, sanitizeName(service)+"_"+sanitizeName(account)+".dpapi")
	return os.WriteFile(p, []byte("dpapi:"+base64.StdEncoding.EncodeToString(enc)), 0600)
}

func loadLocalLockedSecret(service, account string) (string, error) {
	dir, err := secretsDir()
	if err != nil {
		return "", err
	}
	p := filepath.Join(dir, sanitizeName(service)+"_"+sanitizeName(account)+".dpapi")
	raw, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	const prefix = "dpapi:"
	if len(raw) <= len(prefix) || string(raw[:len(prefix)]) != prefix {
		return "", errors.New("invalid encrypted secret format")
	}
	cipher, err := base64.StdEncoding.DecodeString(string(raw[len(prefix):]))
	if err != nil {
		return "", err
	}
	plain, err := dpapiUnprotect(cipher)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
