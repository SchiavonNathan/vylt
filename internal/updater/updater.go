package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"vylt/internal/appenv"
)

// CurrentVersion is embedded at build time (override via -ldflags "-X vylt/internal/updater.CurrentVersion=...").
var CurrentVersion = "1.4.0"

// ErrStoreManaged is returned when self-updating is blocked because Vylt is packaged for Microsoft Store (MSIX).
var ErrStoreManaged = errors.New("updates are managed by Microsoft Store")

// Sentinel errors used to classify standalone update failures for clear UI feedback.
var (
	ErrRateLimited      = errors.New("update server rate limit exceeded")
	ErrServerStatus     = errors.New("update server returned error status")
	ErrChecksumMismatch = errors.New("sha256 verification failed")
	ErrWriteFailed      = errors.New("failed to write update file")
)

// ErrorKind categorizes update check/download failures so the UI can show actionable messages.
type ErrorKind string

const (
	ErrKindNone       ErrorKind = ""
	ErrKindNetwork    ErrorKind = "network"
	ErrKindRateLimit  ErrorKind = "ratelimit"
	ErrKindChecksum   ErrorKind = "checksum"
	ErrKindPermission ErrorKind = "permission"
	ErrKindServer     ErrorKind = "server"
	ErrKindUnknown    ErrorKind = "unknown"
)

// ClassifyError maps an update check or download error to a user-facing ErrorKind.
func ClassifyError(err error) ErrorKind {
	if err == nil {
		return ErrKindNone
	}
	if errors.Is(err, ErrChecksumMismatch) {
		return ErrKindChecksum
	}
	if errors.Is(err, ErrRateLimited) {
		return ErrKindRateLimit
	}
	if errors.Is(err, ErrWriteFailed) || errors.Is(err, os.ErrPermission) {
		return ErrKindPermission
	}
	if errors.Is(err, ErrServerStatus) {
		return ErrKindServer
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return ErrKindNetwork
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return ErrKindNetwork
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return ErrKindNetwork
	}
	return ErrKindUnknown
}

const LatestReleaseAPI = "https://api.github.com/repos/SchiavonNathan/vylt/releases/latest"

type ReleaseInfo struct {
	TagName        string
	HTMLURL        string
	ExeURL         string
	ChecksumURL    string
	MSIURL         string
	MSIChecksumURL string
}

type ghReleasePayload struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// CheckLatest contacts GitHub's public releases API (no token required, no telemetry sent)
// and returns the latest stable release metadata if newer than CurrentVersion.
// When running as a Microsoft Store / MSIX package, external update checks are disabled.
func CheckLatest(ctx context.Context) (*ReleaseInfo, bool, error) {
	if appenv.IsStoreManaged() {
		return nil, false, ErrStoreManaged
	}
	return CheckLatestFromURL(ctx, LatestReleaseAPI, CurrentVersion)
}

func CheckLatestFromURL(ctx context.Context, apiURL, currentVer string) (*ReleaseInfo, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", "Vylt/"+currentVer)
	req.Header.Set("Accept", "application/vnd.github+json")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusForbidden {
		return nil, false, fmt.Errorf("%w: github api status %d", ErrRateLimited, resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("%w: github api status %d", ErrServerStatus, resp.StatusCode)
	}

	var payload ghReleasePayload
	if err := json.NewDecoder(io.LimitReader(resp.Body, 512*1024)).Decode(&payload); err != nil {
		return nil, false, err
	}
	if payload.TagName == "" {
		return nil, false, errors.New("empty release tag")
	}

	info := &ReleaseInfo{
		TagName: payload.TagName,
		HTMLURL: payload.HTMLURL,
	}
	for _, a := range payload.Assets {
		switch strings.ToLower(a.Name) {
		case "vylt.exe":
			info.ExeURL = a.BrowserDownloadURL
		case "vylt.exe.sha256":
			info.ChecksumURL = a.BrowserDownloadURL
		case "vylt-setup.msi":
			info.MSIURL = a.BrowserDownloadURL
		case "vylt-setup.msi.sha256":
			info.MSIChecksumURL = a.BrowserDownloadURL
		}
	}

	hasUpdate := CompareSemver(currentVer, payload.TagName) < 0
	return info, hasUpdate, nil
}

// CompareSemver compares two semantic version strings (ignoring leading 'v' and pre-release suffixes).
// Returns -1 if a < b, 0 if a == b, +1 if a > b.
func CompareSemver(a, b string) int {
	pa := parseSemver(a)
	pb := parseSemver(b)
	for i := 0; i < 3; i++ {
		if pa[i] < pb[i] {
			return -1
		}
		if pa[i] > pb[i] {
			return 1
		}
	}
	return 0
}

func parseSemver(s string) [3]int {
	s = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(s), "v"))
	if idx := strings.IndexAny(s, "-+"); idx >= 0 {
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	var out [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		n, _ := strconv.Atoi(parts[i])
		out[i] = n
	}
	return out
}

// VerifySHA256 verifies data against the contents of Vylt.exe.sha256 ("<64-hex>  Vylt.exe").
func VerifySHA256(data []byte, checksumContent string) error {
	fields := strings.Fields(strings.TrimSpace(checksumContent))
	if len(fields) == 0 || len(fields[0]) != 64 {
		return fmt.Errorf("%w: invalid sha256 checksum file", ErrChecksumMismatch)
	}
	expected := strings.ToLower(fields[0])
	sum := sha256.Sum256(data)
	actual := hex.EncodeToString(sum[:])
	if actual != expected {
		return fmt.Errorf("%w: expected %s, got %s", ErrChecksumMismatch, expected, actual)
	}
	return nil
}

const maxDownloadBytes = 64 * 1024 * 1024 // 64 MB safety cap

// DownloadVerified downloads assetURL with progress reporting and verifies SHA-256 against checksumURL when provided.
func DownloadVerified(ctx context.Context, assetURL, checksumURL string, onProgress func(pct int)) ([]byte, error) {
	if assetURL == "" {
		return nil, errors.New("empty asset url")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Vylt/"+CurrentVersion)

	client := &http.Client{Timeout: 3 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("%w: download status %d", ErrRateLimited, resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: download status %d", ErrServerStatus, resp.StatusCode)
	}

	total := resp.ContentLength
	var data []byte
	if total > 0 && total <= maxDownloadBytes {
		data = make([]byte, 0, total)
	}

	buf := make([]byte, 32*1024)
	lastPct := -1
	var readTotal int64
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			readTotal += int64(n)
			if readTotal > maxDownloadBytes {
				return nil, errors.New("download exceeds maximum size limit")
			}
			data = append(data, buf[:n]...)
			if onProgress != nil && total > 0 {
				pct := int((readTotal * 100) / total)
				if pct > 100 {
					pct = 100
				}
				if pct != lastPct {
					lastPct = pct
					onProgress(pct)
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return nil, rerr
		}
	}
	if onProgress != nil && lastPct < 100 {
		onProgress(100)
	}

	if checksumURL != "" {
		creq, err := http.NewRequestWithContext(ctx, http.MethodGet, checksumURL, nil)
		if err != nil {
			return nil, err
		}
		creq.Header.Set("User-Agent", "Vylt/"+CurrentVersion)
		cresp, err := client.Do(creq)
		if err != nil {
			return nil, fmt.Errorf("checksum download failed: %w", err)
		}
		defer cresp.Body.Close()
		if cresp.StatusCode == http.StatusTooManyRequests || cresp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("%w: checksum status %d", ErrRateLimited, cresp.StatusCode)
		}
		if cresp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%w: checksum status %d", ErrServerStatus, cresp.StatusCode)
		}
		cbytes, err := io.ReadAll(io.LimitReader(cresp.Body, 4096))
		if err != nil {
			return nil, err
		}
		if err := VerifySHA256(data, string(cbytes)); err != nil {
			return nil, err
		}
	}
	return data, nil
}
