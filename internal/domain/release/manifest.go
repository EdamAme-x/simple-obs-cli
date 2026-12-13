// Package release models published releases: the update manifest and versions.
package release

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Asset is one downloadable binary.
type Asset struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

// Manifest describes one release; it is served from the dist branch.
type Manifest struct {
	Version     string           `json:"version"`
	PublishedAt string           `json:"published_at,omitempty"`
	Assets      map[string]Asset `json:"assets"`
}

// Platform returns the asset key for an OS/arch pair, e.g. linux_amd64.
func Platform(goos, goarch string) string { return goos + "_" + goarch }

// ParseManifest decodes and validates a manifest.
func ParseManifest(b []byte) (*Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	return &m, m.Validate()
}

// Validate checks the manifest is complete and well-formed.
func (m *Manifest) Validate() error {
	if !IsVersion(m.Version) {
		return fmt.Errorf("manifest: invalid version %q", m.Version)
	}
	if len(m.Assets) == 0 {
		return errors.New("manifest: no assets")
	}
	for k, a := range m.Assets {
		if a.URL == "" {
			return fmt.Errorf("manifest: %s: missing url", k)
		}
		if b, err := hex.DecodeString(a.SHA256); err != nil || len(b) != 32 {
			return fmt.Errorf("manifest: %s: invalid sha256", k)
		}
	}
	return nil
}

// Asset returns the asset for a platform.
func (m *Manifest) Asset(platform string) (Asset, error) {
	if a, ok := m.Assets[platform]; ok {
		return a, nil
	}
	keys := make([]string, 0, len(m.Assets))
	for k := range m.Assets {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return Asset{}, fmt.Errorf("no build for %s in %s (available: %s)", platform, m.Version, strings.Join(keys, ", "))
}

// Encode writes the manifest with one asset per line and "url" before
// "sha256". install.sh relies on that key order to parse it without jq.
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
		sep := ","
		if i == len(keys)-1 {
			sep = ""
		}
		fmt.Fprintf(&b, "    %s: {\"url\": %s, \"sha256\": %s}%s\n", str(k), str(m.Assets[k].URL), str(m.Assets[k].SHA256), sep)
	}
	b.WriteString("  }\n}\n")
	return b.Bytes()
}
