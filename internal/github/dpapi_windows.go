//go:build windows

package github

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	cryptProtectUIForbidden = 0x1
	createNoWindow          = 0x08000000
)

var (
	modCrypt32             = syscall.NewLazyDLL("crypt32.dll")
	modKernel32            = syscall.NewLazyDLL("kernel32.dll")
	procCryptProtectData   = modCrypt32.NewProc("CryptProtectData")
	procCryptUnprotectData = modCrypt32.NewProc("CryptUnprotectData")
	procLocalFree          = modKernel32.NewProc("LocalFree")
)

type dataBlob struct {
	cbData uint32
	pbData *byte
}

// ProtectToken encrypts a plaintext token for the current Windows user using DPAPI
// and returns a base64-encoded string. An empty input returns "", nil.
func ProtectToken(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}

	raw := []byte(plain)
	inBlob := dataBlob{
		cbData: uint32(len(raw)),
		pbData: &raw[0],
	}
	var outBlob dataBlob

	r1, _, callErr := procCryptProtectData.Call(
		uintptr(unsafe.Pointer(&inBlob)),
		0,
		0,
		0,
		0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&outBlob)),
	)
	runtime.KeepAlive(raw)
	if r1 == 0 {
		if callErr != nil && !errors.Is(callErr, syscall.Errno(0)) {
			return "", fmt.Errorf("CryptProtectData failed: %w", callErr)
		}
		return "", errors.New("CryptProtectData failed")
	}
	if outBlob.pbData != nil {
		defer procLocalFree.Call(uintptr(unsafe.Pointer(outBlob.pbData)))
	}
	if outBlob.cbData == 0 || outBlob.pbData == nil {
		return "", nil
	}

	encrypted := make([]byte, outBlob.cbData)
	copy(encrypted, unsafe.Slice(outBlob.pbData, outBlob.cbData))
	return base64.StdEncoding.EncodeToString(encrypted), nil
}

// UnprotectToken decrypts a base64-encoded DPAPI blob back into the plaintext token.
// An empty input returns "", nil.
func UnprotectToken(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}

	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("decode base64 token: %w", err)
	}
	if len(raw) == 0 {
		return "", nil
	}

	inBlob := dataBlob{
		cbData: uint32(len(raw)),
		pbData: &raw[0],
	}
	var outBlob dataBlob

	r1, _, callErr := procCryptUnprotectData.Call(
		uintptr(unsafe.Pointer(&inBlob)),
		0,
		0,
		0,
		0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&outBlob)),
	)
	runtime.KeepAlive(raw)
	if r1 == 0 {
		if callErr != nil && !errors.Is(callErr, syscall.Errno(0)) {
			return "", fmt.Errorf("CryptUnprotectData failed: %w", callErr)
		}
		return "", errors.New("CryptUnprotectData failed")
	}
	if outBlob.pbData != nil {
		defer procLocalFree.Call(uintptr(unsafe.Pointer(outBlob.pbData)))
	}
	if outBlob.cbData == 0 || outBlob.pbData == nil {
		return "", nil
	}

	plain := make([]byte, outBlob.cbData)
	copy(plain, unsafe.Slice(outBlob.pbData, outBlob.cbData))
	return string(plain), nil
}

// ImportTokenFromGHCLI attempts to read the authenticated token and login username
// from the GitHub CLI (`gh`) if installed and logged in.
func ImportTokenFromGHCLI(ctx context.Context) (string, string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	token, err := runHiddenGH(ctx, "auth", "token")
	if err != nil {
		return "", "", fmt.Errorf("gh auth token: %w", err)
	}
	if token == "" {
		return "", "", errors.New("gh auth token returned empty output")
	}

	username, err := runHiddenGH(ctx, "api", "user", "--jq", ".login")
	if err != nil {
		return "", "", fmt.Errorf("gh api user: %w", err)
	}
	username = strings.Trim(username, "\"' \t\r\n")
	if username == "" {
		return "", "", errors.New("gh api user returned empty login")
	}

	return token, username, nil
}

func runHiddenGH(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: createNoWindow,
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg != "" {
			return "", fmt.Errorf("%w: %s", err, errMsg)
		}
		return "", err
	}
	return strings.TrimSpace(stdout.String()), nil
}
