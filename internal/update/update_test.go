package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		current, latest string
		want            bool
	}{
		{"0.1.0", "v0.1.0", false},
		{"v0.1.0", "0.1.0", false},
		{"0.1.0", "v0.1.1", true},
		{"0.1.9", "v0.2.0", true},
		{"0.9.9", "v1.0.0", true},
		{"1.0.0", "v1.0.0-rc1", false},
		{"0.1.0-rc1", "v0.1.0", true},
		{"0.1.0", "v0.1.0+meta", false},
	}
	for _, tc := range cases {
		if got := Newer(tc.current, tc.latest); got != tc.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", tc.current, tc.latest, got, tc.want)
		}
	}
}

type fakeReleaseServer struct {
	server      *httptest.Server
	assetBody   []byte
	checksums   string
	assetName   string
	hits        atomic.Int32
	noChecksums bool
	status      int
}

func newFakeReleaseServer(t *testing.T, tag string) *fakeReleaseServer {
	t.Helper()
	fs := &fakeReleaseServer{
		assetBody: []byte("new aniyoru binary " + tag),
		assetName: AssetName(),
		status:    http.StatusOK,
	}
	sum := sha256.Sum256(fs.assetBody)
	fs.checksums = fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), fs.assetName)

	mux := http.NewServeMux()
	fs.server = httptest.NewServer(mux)
	t.Cleanup(fs.server.Close)

	mux.HandleFunc("/repos/owner/repo/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		fs.hits.Add(1)
		if fs.status != http.StatusOK {
			http.Error(w, "boom", fs.status)
			return
		}
		rel := Release{
			TagName: tag,
			Name:    "aniyoru " + tag,
			Assets: []Asset{
				{
					Name:               fs.assetName,
					BrowserDownloadURL: fs.server.URL + "/download/" + fs.assetName,
					Size:               int64(len(fs.assetBody)),
				},
			},
		}
		if !fs.noChecksums {
			rel.Assets = append(rel.Assets, Asset{
				Name:               "checksums.txt",
				BrowserDownloadURL: fs.server.URL + "/download/checksums.txt",
			})
		}
		_ = json.NewEncoder(w).Encode(rel)
	})
	mux.HandleFunc("/download/checksums.txt", func(w http.ResponseWriter, r *http.Request) {
		if fs.noChecksums {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(fs.checksums))
	})
	mux.HandleFunc("/download/"+fs.assetName, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(fs.assetBody)
	})

	oldBase := APIBase
	APIBase = fs.server.URL
	t.Cleanup(func() { APIBase = oldBase })
	return fs
}

func fakeExecutable(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "aniyoru")
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatalf("write fake executable: %v", err)
	}
	return path
}

func TestLatestAndApply(t *testing.T) {
	fs := newFakeReleaseServer(t, "v0.2.0")
	exe := fakeExecutable(t, "old binary")

	rel, err := Latest(context.Background(), fs.server.Client(), "owner/repo")
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if rel.TagName != "v0.2.0" || !Newer("0.1.0", rel.TagName) {
		t.Fatalf("unexpected release: %+v", rel)
	}
	version, err := Apply(context.Background(), fs.server.Client(), rel, exe)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if version != "0.2.0" {
		t.Fatalf("installed version = %q, want 0.2.0", version)
	}
	got, err := os.ReadFile(exe)
	if err != nil {
		t.Fatalf("read updated exe: %v", err)
	}
	if string(got) != string(fs.assetBody) {
		t.Fatalf("exe content = %q, want %q", got, fs.assetBody)
	}
	info, err := os.Stat(exe)
	if err != nil {
		t.Fatalf("stat updated exe: %v", err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("updated exe is not executable: %v", info.Mode())
	}
	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), ".aniyoru-update-*"))
	if len(leftovers) != 0 {
		t.Fatalf("temp update files left behind: %v", leftovers)
	}
}

func TestApplyChecksumMismatchLeavesOldBinary(t *testing.T) {
	fs := newFakeReleaseServer(t, "v0.2.0")
	fs.checksums = strings.Repeat("0", 64) + "  " + fs.assetName + "\n"
	exe := fakeExecutable(t, "old binary")

	rel, err := Latest(context.Background(), fs.server.Client(), "owner/repo")
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if _, err := Apply(context.Background(), fs.server.Client(), rel, exe); err == nil {
		t.Fatal("Apply succeeded with a bad checksum")
	}
	got, _ := os.ReadFile(exe)
	if string(got) != "old binary" {
		t.Fatalf("old binary was modified: %q", got)
	}
	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), ".aniyoru-update-*"))
	if len(leftovers) != 0 {
		t.Fatalf("temp update files left behind: %v", leftovers)
	}
}

func TestApplyRequiresChecksum(t *testing.T) {
	fs := newFakeReleaseServer(t, "v0.2.0")
	fs.noChecksums = true
	exe := fakeExecutable(t, "old binary")
	rel, err := Latest(context.Background(), fs.server.Client(), "owner/repo")
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if _, err := Apply(context.Background(), fs.server.Client(), rel, exe); err == nil || !strings.Contains(err.Error(), "no SHA-256 checksum") {
		t.Fatalf("Apply error = %v, want missing checksum error", err)
	}
}

func TestApplyUsesAssetDigestFallback(t *testing.T) {
	fs := newFakeReleaseServer(t, "v0.2.0")
	fs.noChecksums = true
	exe := fakeExecutable(t, "old binary")
	rel, err := Latest(context.Background(), fs.server.Client(), "owner/repo")
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	sum := sha256.Sum256(fs.assetBody)
	rel.Assets[0].Digest = "sha256:" + hex.EncodeToString(sum[:])
	if _, err := Apply(context.Background(), fs.server.Client(), rel, exe); err != nil {
		t.Fatalf("Apply with asset digest fallback: %v", err)
	}
}

func TestAutoUpdateInstallsAndChecksEveryLaunch(t *testing.T) {
	fs := newFakeReleaseServer(t, "v0.2.0")
	exe := fakeExecutable(t, "old binary")

	res, err := AutoUpdate(context.Background(), fs.server.Client(), "owner/repo", "0.1.0", exe)
	if err != nil {
		t.Fatalf("AutoUpdate: %v", err)
	}
	if !res.Updated || res.Version != "0.2.0" {
		t.Fatalf("unexpected first result: %+v", res)
	}
	got, _ := os.ReadFile(exe)
	if string(got) != string(fs.assetBody) {
		t.Fatalf("binary not updated: %q", got)
	}

	res, err = AutoUpdate(context.Background(), fs.server.Client(), "owner/repo", "0.2.0", exe)
	if err != nil || res.Updated {
		t.Fatalf("second result = %+v, err=%v", res, err)
	}
	if fs.hits.Load() != 2 {
		t.Fatalf("API hits = %d, want 2", fs.hits.Load())
	}
}

func TestAutoUpdateFailedCheck(t *testing.T) {
	fs := newFakeReleaseServer(t, "v0.2.0")
	fs.status = http.StatusInternalServerError
	exe := fakeExecutable(t, "old binary")

	res, err := AutoUpdate(context.Background(), fs.server.Client(), "owner/repo", "0.1.0", exe)
	if err == nil {
		t.Fatal("expected check error")
	}
	if res.Updated {
		t.Fatalf("unexpected result: %+v", res)
	}
}
