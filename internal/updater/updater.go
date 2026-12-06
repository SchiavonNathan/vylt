package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// CurrentVersion is embedded at build time (override via -ldflags "-X vylt/internal/updater.CurrentVersion=...").
var CurrentVersion = "1.1.0"

const LatestReleaseAPI = "https://api.github.com/repos/SchiavonNathan/vylt/releases/latest"

type ReleaseInfo struct {
	TagName     string
	HTMLURL     string
	ExeURL      string
	ChecksumURL string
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
func CheckLatest(ctx context.Context) (*ReleaseInfo, bool, error) {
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

	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("github api status %d", resp.StatusCode)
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
		return errors.New("invalid sha256 checksum file")
	}
	expected := strings.ToLower(fields[0])
	sum := sha256.Sum256(data)
	actual := hex.EncodeToString(sum[:])
	if actual != expected {
		return fmt.Errorf("sha256 mismatch: expected %s, got %s", expected, actual)
	}
	return nil
}
