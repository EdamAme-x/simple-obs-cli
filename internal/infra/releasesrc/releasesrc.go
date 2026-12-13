// Package releasesrc reads update manifests from the dist branch and downloads binaries.
package releasesrc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/release"
	"github.com/EdamAme-x/simple-obs-cli/internal/infra/httpget"
)

// DefaultBaseURL serves manifest.json and versions/<tag>.json.
const DefaultBaseURL = "https://raw.githubusercontent.com/EdamAme-x/simple-obs-cli/dist"

const maxBinary = 256 << 20

// Source implements usecase.ReleaseSource.
type Source struct {
	Client  *http.Client
	BaseURL string // DefaultBaseURL when empty
}

// ManifestURL returns the manifest location for version ("" or "latest" = newest).
func ManifestURL(base, version string) string {
	if base == "" {
		base = DefaultBaseURL
	}
	base = strings.TrimSuffix(base, "/")
	if version == "" || version == "latest" {
		return base + "/manifest.json"
	}
	return base + "/versions/" + release.Canonical(version) + ".json"
}

func (s Source) Manifest(ctx context.Context, version string) (*release.Manifest, error) {
	b, err := httpget.Get(ctx, s.Client, ManifestURL(s.BaseURL, version), 1<<20)
	if err != nil {
		return nil, err
	}
	return release.ParseManifest(b)
}

// Download fetches an asset and verifies its SHA-256.
func (s Source) Download(ctx context.Context, a release.Asset) ([]byte, error) {
	b, err := httpget.Get(ctx, s.Client, a.URL, maxBinary)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), a.SHA256) {
		return nil, fmt.Errorf("checksum mismatch for %s", a.URL)
	}
	return b, nil
}
