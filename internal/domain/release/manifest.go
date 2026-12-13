// Package release models published releases: the update manifest and versions.
package release

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/valid"
)

// Asset is one downloadable binary.
type Asset struct {
	URL    string `json:"url" validate:"required,http_url"`
	SHA256 string `json:"sha256" validate:"required,len=64,hexadecimal"`
}

// Manifest describes one release; it is served from the dist branch.
type Manifest struct {
	Version     string           `json:"version" validate:"required,semver"`
	PublishedAt string           `json:"published_at,omitempty" validate:"omitempty,datetime=2006-01-02T15:04:05Z07:00"`
	Assets      map[string]Asset `json:"assets" validate:"required,min=1,dive,keys,platform,endkeys"`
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

// Validate checks the manifest against its field rules.
func (m *Manifest) Validate() error { return valid.Struct("manifest", m) }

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
