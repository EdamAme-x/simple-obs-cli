package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func sha(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

const zeroSum = "0000000000000000000000000000000000000000000000000000000000000000"

func TestValidate(t *testing.T) {
	good := Asset{URL: "https://x/y", SHA256: zeroSum}
	cases := map[string]Manifest{
		"bad version": {Version: "1.0", Assets: map[string]Asset{"a_b": good}},
		"no assets":   {Version: "v1.0.0"},
		"no url":      {Version: "v1.0.0", Assets: map[string]Asset{"a_b": {SHA256: zeroSum}}},
		"short sum":   {Version: "v1.0.0", Assets: map[string]Asset{"a_b": {URL: "u", SHA256: "abc"}}},
		"hex sum":     {Version: "v1.0.0", Assets: map[string]Asset{"a_b": {URL: "u", SHA256: strings.Repeat("z", 64)}}},
	}
	for name, m := range cases {
		if m.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	m := Manifest{Version: "v1.0.0", Assets: map[string]Asset{"a_b": good}}
	if err := m.Validate(); err != nil {
		t.Error(err)
	}
}

func TestFromChecksumsAndJSON(t *testing.T) {
	in := zeroSum + "  obs-cli_linux_amd64\n" +
		strings.Replace(zeroSum, "0", "a", 1) + " *obs-cli_windows_amd64.exe\n" +
		zeroSum + "  obs-cli_1.0.0_sbom.json\n" + // ignored: not a binary
		zeroSum + "  other_linux_amd64\n" + // ignored: other project
		"garbage line with words\n\n"
	m, err := FromChecksums("v1.0.0", "https://dl/v1.0.0/", strings.NewReader(in), time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("x", 3600)))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Assets) != 2 || m.Assets["windows_amd64"].URL != "https://dl/v1.0.0/obs-cli_windows_amd64.exe" || m.PublishedAt != "2026-01-02T02:04:05Z" {
		t.Fatalf("%+v", m)
	}
	b := m.Encode()
	want := `{
  "version": "v1.0.0",
  "published_at": "2026-01-02T02:04:05Z",
  "assets": {
    "linux_amd64": {"url": "https://dl/v1.0.0/obs-cli_linux_amd64", "sha256": "` + zeroSum + `"},
    "windows_amd64": {"url": "https://dl/v1.0.0/obs-cli_windows_amd64.exe", "sha256": "a` + zeroSum[1:] + `"}
  }
}
`
	if string(b) != want {
		t.Errorf("layout changed (install.sh depends on it):\n%s", b)
	}
	var back Manifest
	if err := json.Unmarshal(b, &back); err != nil || back.Assets["linux_amd64"] != m.Assets["linux_amd64"] || back.Version != "v1.0.0" {
		t.Errorf("round trip: %+v %v", back, err)
	}
	if _, err := FromChecksums("v1.0.0", "x", strings.NewReader("nothing"), time.Time{}); err == nil {
		t.Error("empty checksums accepted")
	}
	m2, _ := FromChecksums("v1.0.0", "x", strings.NewReader(zeroSum+"  obs-cli_linux_amd64"), time.Time{})
	if b := m2.Encode(); strings.Contains(string(b), "published_at") {
		t.Error("zero time written")
	}
}

func TestAssetLookup(t *testing.T) {
	m := Manifest{Version: "v1.0.0", Assets: map[string]Asset{"linux_amd64": {URL: "u"}, "darwin_arm64": {URL: "v"}}}
	if a, err := m.Asset("linux_amd64"); err != nil || a.URL != "u" {
		t.Error(a, err)
	}
	if _, err := m.Asset("plan9_386"); err == nil || !strings.Contains(err.Error(), "available: darwin_arm64, linux_amd64") {
		t.Error(err)
	}
	if Platform("linux", "arm64") != "linux_arm64" {
		t.Error("Platform")
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		cur, latest string
		want        bool
	}{
		{"v1.0.0", "v1.0.1", true}, {"1.0.0", "v1.1.0", true}, {"v1.2.0", "v1.10.0", true},
		{"v1.0.0", "v1.0.0", false}, {"v2.0.0", "v1.9.9", false}, {"v1.0.0-rc.1", "v1.0.0", true},
		{"dev", "v1.0.0", false}, {"v1.0.0", "garbage", false}, {"", "v1.0.0", false},
	} {
		if got := Newer(c.cur, c.latest); got != c.want {
			t.Errorf("Newer(%s, %s) = %v", c.cur, c.latest, got)
		}
	}
}

func TestManifestURL(t *testing.T) {
	for _, c := range [][3]string{
		{"https://b/", "", "https://b/manifest.json"}, {"https://b", "latest", "https://b/manifest.json"},
		{"https://b", "1.2.3", "https://b/versions/v1.2.3.json"}, {"https://b", "v1.2.3", "https://b/versions/v1.2.3.json"},
	} {
		if got := ManifestURL(c[0], c[1]); got != c[2] {
			t.Errorf("ManifestURL(%s, %s) = %s", c[0], c[1], got)
		}
	}
	if !strings.HasPrefix(DefaultBaseURL, "https://raw.githubusercontent.com/") {
		t.Error("default base must be raw.githubusercontent.com")
	}
}

func TestCheckURL(t *testing.T) {
	for u, ok := range map[string]bool{
		"https://example.com/x": true, "http://127.0.0.1:1/x": true, "http://localhost/x": true, "http://[::1]/x": true,
		"http://example.com/x": false, "file:///etc/passwd": false, "ftp://x": false, "://": false,
	} {
		if (checkURL(u) == nil) != ok {
			t.Errorf("checkURL(%s) ok=%v", u, !ok)
		}
	}
}

type site struct {
	*httptest.Server
	bin []byte
}

func newSite(t *testing.T, bin []byte, sum string) *site {
	s := &site{bin: bin}
	mux := http.NewServeMux()
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	m := &Manifest{Version: "v2.0.0", Assets: map[string]Asset{"test_arch": {URL: s.URL + "/bin", SHA256: sum}}}
	mb := m.Encode()
	mux.HandleFunc("/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "obs-cli-updater" {
			http.Error(w, "ua", http.StatusBadRequest)
			return
		}
		w.Write(mb)
	})
	mux.HandleFunc("/bad.json", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("{")) })
	mux.HandleFunc("/invalid.json", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"version":"x"}`)) })
	mux.HandleFunc("/huge.json", func(w http.ResponseWriter, r *http.Request) { w.Write(make([]byte, 2<<20)) })
	mux.HandleFunc("/bin", func(w http.ResponseWriter, r *http.Request) { w.Write(s.bin) })
	return s
}

func TestFetch(t *testing.T) {
	ctx := context.Background()
	s := newSite(t, []byte("x"), zeroSum)
	m, err := Fetch(ctx, http.DefaultClient, s.URL+"/manifest.json")
	if err != nil || m.Version != "v2.0.0" {
		t.Fatal(m, err)
	}
	for _, p := range []string{"/missing.json", "/bad.json", "/invalid.json", "/huge.json"} {
		if _, err := Fetch(ctx, http.DefaultClient, s.URL+p); err == nil {
			t.Errorf("%s: accepted", p)
		}
	}
	if _, err := Fetch(ctx, http.DefaultClient, "http://example.com/manifest.json"); err == nil || !strings.Contains(err.Error(), "non-https") {
		t.Error(err)
	}
	if _, err := Fetch(ctx, http.DefaultClient, "http://127.0.0.1:1/manifest.json"); err == nil {
		t.Error("unreachable accepted")
	}
}

func TestApply(t *testing.T) {
	ctx := context.Background()
	newBin := []byte("#!/bin/sh\necho new\n")
	s := newSite(t, newBin, sha(newBin))
	target := filepath.Join(t.TempDir(), "obs-cli")
	if err := os.WriteFile(target, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	m, _ := Fetch(ctx, http.DefaultClient, s.URL+"/manifest.json")
	a, _ := m.Asset("test_arch")
	if err := Apply(ctx, http.DefaultClient, a, target); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(target)
	if string(got) != string(newBin) {
		t.Errorf("target = %q", got)
	}
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(target); st.Mode().Perm()&0o100 == 0 {
			t.Errorf("not executable: %v", st.Mode())
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(target))
	if len(entries) != 1 {
		t.Errorf("leftover files: %v", entries)
	}
}

func TestApplyChecksumMismatch(t *testing.T) {
	ctx := context.Background()
	s := newSite(t, []byte("tampered"), sha([]byte("original")))
	target := filepath.Join(t.TempDir(), "obs-cli")
	os.WriteFile(target, []byte("old"), 0o755)
	err := Apply(ctx, http.DefaultClient, Asset{URL: s.URL + "/bin", SHA256: sha([]byte("original"))}, target)
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(target); string(got) != "old" {
		t.Error("target modified on failed update")
	}
	if err := Apply(ctx, http.DefaultClient, Asset{URL: "http://example.com/bin", SHA256: zeroSum}, target); err == nil {
		t.Error("non-https download accepted")
	}
}
