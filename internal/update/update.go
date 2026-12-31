// Package update implements GitHub-release based self-updates for aniyoru.
package update

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// APIBase is the GitHub API base URL. It is a variable so tests can point at a
// local server.
var APIBase = "https://api.github.com"

const (
	maxJSONSize     = 2 << 20
	maxChecksumSize = 1 << 20
	maxAssetSize    = 200 << 20
)

// Asset is one file attached to a GitHub release.
type Asset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
	Digest             string `json:"digest"`
}

// Release is the subset of the GitHub release API used by the updater.
type Release struct {
	TagName    string  `json:"tag_name"`
	Name       string  `json:"name"`
	HTMLURL    string  `json:"html_url"`
	Assets     []Asset `json:"assets"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
}

// AssetName returns the release asset name for the running platform.
func AssetName() string {
	name := "aniyoru-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// Latest fetches the latest published (non-prerelease) release.
func Latest(ctx context.Context, client *http.Client, repo string) (*Release, error) {
	repo = strings.TrimSpace(repo)
	if repo == "" || !strings.Contains(repo, "/") {
		return nil, fmt.Errorf("invalid GitHub repository %q (expected owner/name)", repo)
	}
	if client == nil {
		client = http.DefaultClient
	}
	u := strings.TrimRight(APIBase, "/") + "/repos/" + repo + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "aniyoru-updater")
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("no releases found for %s (or repository is private)", repo)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		msg := strings.TrimSpace(string(body))
		if msg != "" {
			return nil, fmt.Errorf("GitHub API: HTTP %d: %s", resp.StatusCode, msg)
		}
		return nil, fmt.Errorf("GitHub API: HTTP %d", resp.StatusCode)
	}
	var rel Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxJSONSize)).Decode(&rel); err != nil {
		return nil, fmt.Errorf("decode release: %w", err)
	}
	if rel.TagName == "" {
		return nil, errors.New("release has no tag_name")
	}
	return &rel, nil
}

// CleanVersion strips a leading "v" for display.
func CleanVersion(v string) string {
	return strings.TrimPrefix(strings.TrimSpace(v), "v")
}

// Newer reports whether latest is a newer semantic version than current.
func Newer(current, latest string) bool {
	return compareVersions(latest, current) > 0
}

func compareVersions(a, b string) int {
	aCore, aPre := splitVersion(a)
	bCore, bPre := splitVersion(b)
	n := max(len(aCore), len(bCore))
	for i := 0; i < n; i++ {
		var av, bv int
		if i < len(aCore) {
			av = aCore[i]
		}
		if i < len(bCore) {
			bv = bCore[i]
		}
		if av != bv {
			if av > bv {
				return 1
			}
			return -1
		}
	}
	if aPre == bPre {
		return 0
	}
	if aPre == "" {
		return 1 // 1.0.0 > 1.0.0-rc1
	}
	if bPre == "" {
		return -1
	}
	return strings.Compare(aPre, bPre)
}

func splitVersion(v string) ([]int, string) {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	if i := strings.IndexByte(v, '+'); i >= 0 {
		v = v[:i]
	}
	pre := ""
	if i := strings.IndexByte(v, '-'); i >= 0 {
		pre = v[i+1:]
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	out := make([]int, len(parts))
	for i, p := range parts {
		// Parse the leading numeric part so versions like "0.2.0rc1" still
		// compare sensibly.
		j := 0
		for j < len(p) && p[j] >= '0' && p[j] <= '9' {
			j++
		}
		if j > 0 {
			if n, err := strconv.Atoi(p[:j]); err == nil {
				out[i] = n
			}
		}
	}
	return out, pre
}

func findAsset(rel *Release, name string) (Asset, bool) {
	for _, a := range rel.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return Asset{}, false
}

func download(ctx context.Context, client *http.Client, url string, limit int64) ([]byte, error) {
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "aniyoru-updater")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("download %s: HTTP %d", url, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("download %s: file exceeds size limit", url)
	}
	return data, nil
}

// expectedChecksum returns the SHA-256 (lowercase hex) for asset from the
// release's checksums.txt, falling back to the GitHub asset digest.
func expectedChecksum(ctx context.Context, client *http.Client, rel *Release, asset Asset) (string, error) {
	if csAsset, ok := findAsset(rel, "checksums.txt"); ok {
		data, err := download(ctx, client, csAsset.BrowserDownloadURL, maxChecksumSize)
		if err != nil {
			return "", fmt.Errorf("download checksums.txt: %w", err)
		}
		sc := bufio.NewScanner(strings.NewReader(string(data)))
		for sc.Scan() {
			fields := strings.Fields(sc.Text())
			if len(fields) < 2 {
				continue
			}
			name := strings.TrimPrefix(fields[1], "*")
			if name == asset.Name {
				sum := strings.ToLower(fields[0])
				if len(sum) == 64 {
					if _, err := hex.DecodeString(sum); err == nil {
						return sum, nil
					}
				}
			}
		}
	}
	if strings.HasPrefix(strings.ToLower(asset.Digest), "sha256:") {
		sum := strings.ToLower(strings.TrimPrefix(asset.Digest, "sha256:"))
		if len(sum) == 64 {
			if _, err := hex.DecodeString(sum); err == nil {
				return sum, nil
			}
		}
	}
	return "", fmt.Errorf("release %s has no SHA-256 checksum for %s", rel.TagName, asset.Name)
}

// Apply downloads the platform asset for rel, verifies its checksum, and
// atomically replaces exePath. It returns the cleaned version that was
// installed.
func Apply(ctx context.Context, client *http.Client, rel *Release, exePath string) (string, error) {
	if rel == nil {
		return "", errors.New("missing release")
	}
	if client == nil {
		client = http.DefaultClient
	}
	if exePath == "" {
		return "", errors.New("empty executable path")
	}
	absPath, err := filepath.Abs(exePath)
	if err != nil {
		return "", err
	}
	asset, ok := findAsset(rel, AssetName())
	if !ok {
		return "", fmt.Errorf("release %s has no asset for this platform (%s)", rel.TagName, AssetName())
	}
	if asset.BrowserDownloadURL == "" {
		return "", fmt.Errorf("release asset %s has no download URL", asset.Name)
	}
	wantSum, err := expectedChecksum(ctx, client, rel, asset)
	if err != nil {
		return "", err
	}

	// Create the temp file next to the executable so the final rename is
	// atomic and on the same filesystem. Doing this before a large download
	// also fails fast if the install directory is not writable.
	dir := filepath.Dir(absPath)
	tmp, err := os.CreateTemp(dir, ".aniyoru-update-*")
	if err != nil {
		return "", fmt.Errorf("cannot write update to %s: %w (if aniyoru is in a read-only directory, reinstall it or update it with appropriate permissions)", dir, err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	defer cleanup()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.BrowserDownloadURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "aniyoru-updater")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("download %s: HTTP %d", asset.Name, resp.StatusCode)
	}
	hasher := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, hasher), io.LimitReader(resp.Body, maxAssetSize+1))
	if err != nil {
		return "", fmt.Errorf("download %s: %w", asset.Name, err)
	}
	if n > maxAssetSize {
		return "", fmt.Errorf("download %s: file exceeds size limit", asset.Name)
	}
	gotSum := hex.EncodeToString(hasher.Sum(nil))
	if gotSum != wantSum {
		return "", fmt.Errorf("checksum mismatch for %s: got %s, want %s", asset.Name, gotSum, wantSum)
	}
	if err := tmp.Sync(); err != nil {
		return "", err
	}
	if err := tmp.Chmod(0o755); err != nil {
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmpName, absPath); err != nil {
		return "", fmt.Errorf("replace %s: %w", absPath, err)
	}
	return CleanVersion(rel.TagName), nil
}

// AutoResult is the outcome of AutoUpdate.
type AutoResult struct {
	Updated bool   // a new binary was installed
	Version string // newly installed version (without "v") when Updated
	Notice  string // user-facing notice when an update exists but was not installed
}

// AutoUpdate is the background startup path, run on every launch. If a newer
// release exists it downloads, verifies, and installs it. The new binary takes
// effect on the next launch.
func AutoUpdate(ctx context.Context, client *http.Client, repo, current, exePath string) (AutoResult, error) {
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	rel, err := Latest(checkCtx, client, repo)
	cancel()
	if err != nil {
		return AutoResult{}, err
	}
	if !Newer(current, rel.TagName) {
		return AutoResult{}, nil
	}
	version, err := Apply(ctx, client, rel, exePath)
	if err != nil {
		return AutoResult{
			Notice: fmt.Sprintf("Update %s available, but auto-update failed: %v. Run `aniyoru update` or reinstall.", CleanVersion(rel.TagName), err),
		}, nil
	}
	return AutoResult{Updated: true, Version: version}, nil
}
