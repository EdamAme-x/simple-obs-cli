// Package update implements self-update from a release manifest.
//
// Manifests are published by the release workflow to the "dist" branch and
// served from raw.githubusercontent.com:
//
//	<base>/manifest.json          latest release
//	<base>/versions/<tag>.json    a specific release
//
// Binaries are downloaded from the URL in the manifest and verified against
// its SHA-256 before the running executable is replaced.
package update

import (
	"bufio"
	"bytes"
	"context"
	"crypto"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/minio/selfupdate"
	"golang.org/x/mod/semver"
)

// DefaultBaseURL is where manifests live. Override with OBS_CLI_DIST_URL (e.g. an internal mirror).
const DefaultBaseURL = "https://raw.githubusercontent.com/EdamAme-x/simple-obs-cli/dist"

var platformRe = regexp.MustCompile(`^[a-z0-9]+_[a-z0-9]+$`)

// maxBinarySize bounds downloads to protect against a misbehaving server.
const maxBinarySize = 256 << 20

type Asset struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

type Manifest struct {
	Version     string           `json:"version"`
	PublishedAt string           `json:"published_at,omitempty"`
	Assets      map[string]Asset `json:"assets"`
}

// Validate checks the manifest is complete and well-formed.
func (m *Manifest) Validate() error {
	if !semver.IsValid(m.Version) {
		return fmt.Errorf("manifest: invalid version %q", m.Version)
	}
	if len(m.Assets) == 0 {
		return errors.New("manifest: no assets")
	}
	for k, a := range m.Assets {
		if a.URL == "" {
			return fmt.Errorf("manifest: %s: missing url", k)
		}
		if b, err := hex.DecodeString(a.SHA256); err != nil || len(b) != sha256.Size {
			return fmt.Errorf("manifest: %s: invalid sha256", k)
		}
	}
	return nil
}

// Platform returns the asset key for an OS/arch pair, e.g. linux_amd64.
func Platform(goos, goarch string) string { return goos + "_" + goarch }

// Asset returns the asset for a platform.
func (m *Manifest) Asset(platform string) (Asset, error) {
	a, ok := m.Assets[platform]
	if !ok {
		keys := make([]string, 0, len(m.Assets))
		for k := range m.Assets {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return Asset{}, fmt.Errorf("no build for %s in %s (available: %s)", platform, m.Version, strings.Join(keys, ", "))
	}
	return a, nil
}

// Encode writes the manifest as JSON with one asset per line and "url" before
// "sha256". The shell installer relies on that key order to parse it without jq.
func (m *Manifest) Encode() []byte {
	var b bytes.Buffer
	str := func(s string) string { x, _ := json.Marshal(s); return string(x) }
	fmt.Fprintf(&b, "{\n  \"version\": %s,\n", str(m.Version))
	if m.PublishedAt != "" {
		fmt.Fprintf(&b, "  \"published_at\": %s,\n", str(m.PublishedAt))
	}
	b.WriteString("  \"assets\": {\n")
	keys := make([]string, 0, len(m.Assets))
	for k := range m.Assets {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, k := range keys {
		a := m.Assets[k]
		sep := ","
		if i == len(keys)-1 {
			sep = ""
		}
		fmt.Fprintf(&b, "    %s: {\"url\": %s, \"sha256\": %s}%s\n", str(k), str(a.URL), str(a.SHA256), sep)
	}
	b.WriteString("  }\n}\n")
	return b.Bytes()
}

// FromChecksums builds a manifest from a goreleaser checksums.txt
// ("<sha256>  obs-cli_<os>_<arch>[.exe]" per line).
func FromChecksums(version, downloadBase string, checksums io.Reader, publishedAt time.Time) (*Manifest, error) {
	m := &Manifest{Version: version, Assets: map[string]Asset{}}
	if !publishedAt.IsZero() {
		m.PublishedAt = publishedAt.UTC().Format(time.RFC3339)
	}
	sc := bufio.NewScanner(checksums)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 2 {
			continue
		}
		sum, name := f[0], strings.TrimPrefix(f[1], "*")
		plat, ok := strings.CutPrefix(strings.TrimSuffix(name, ".exe"), "obs-cli_")
		if !ok || !platformRe.MatchString(plat) {
			continue // not a binary (e.g. sbom)
		}
		m.Assets[plat] = Asset{URL: strings.TrimSuffix(downloadBase, "/") + "/" + name, SHA256: sum}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return m, m.Validate()
}

// ManifestURL returns the manifest location for "latest" (empty) or a tag.
func ManifestURL(base, version string) string {
	base = strings.TrimSuffix(base, "/")
	if version == "" || version == "latest" {
		return base + "/manifest.json"
	}
	return base + "/versions/" + Canonical(version) + ".json"
}

// Canonical adds the leading "v" when missing.
func Canonical(v string) string {
	if v != "" && !strings.HasPrefix(v, "v") {
		return "v" + v
	}
	return v
}

// Newer reports whether latest is newer than current. Non-semver current
// versions (e.g. "dev") are never considered outdated.
func Newer(current, latest string) bool {
	c, l := Canonical(current), Canonical(latest)
	return semver.IsValid(c) && semver.IsValid(l) && semver.Compare(l, c) > 0
}

// checkURL requires https, except for loopback hosts (tests, local mirrors).
func checkURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.Scheme == "https" {
		return nil
	}
	if u.Scheme == "http" {
		if h := u.Hostname(); h == "localhost" || (net.ParseIP(h) != nil && net.ParseIP(h).IsLoopback()) {
			return nil
		}
	}
	return fmt.Errorf("refusing non-https URL %q", raw)
}

func get(ctx context.Context, c *http.Client, raw string, limit int64) ([]byte, error) {
	if err := checkURL(raw); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "obs-cli-updater")
	res, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", raw, res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("GET %s: response too large", raw)
	}
	return b, nil
}

// Fetch downloads and validates a manifest.
func Fetch(ctx context.Context, c *http.Client, manifestURL string) (*Manifest, error) {
	b, err := get(ctx, c, manifestURL, 1<<20)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("manifest %s: %w", manifestURL, err)
	}
	return &m, m.Validate()
}

// Download fetches an asset and verifies its checksum.
func Download(ctx context.Context, c *http.Client, a Asset) ([]byte, error) {
	b, err := get(ctx, c, a.URL, maxBinarySize)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), a.SHA256) {
		return nil, fmt.Errorf("checksum mismatch for %s", a.URL)
	}
	return b, nil
}

// Apply downloads, verifies and atomically replaces target (empty = running executable).
func Apply(ctx context.Context, c *http.Client, a Asset, target string) error {
	b, err := Download(ctx, c, a)
	if err != nil {
		return err
	}
	sum, _ := hex.DecodeString(a.SHA256)
	err = selfupdate.Apply(bytes.NewReader(b), selfupdate.Options{TargetPath: target, Checksum: sum, Hash: crypto.SHA256})
	if rerr := selfupdate.RollbackError(err); rerr != nil {
		return fmt.Errorf("update failed and rollback failed: %w (original: %v)", rerr, err)
	}
	return err
}
