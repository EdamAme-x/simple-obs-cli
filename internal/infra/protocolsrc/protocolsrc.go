// Package protocolsrc downloads obs-websocket's protocol.json from upstream.
package protocolsrc

import (
	"context"
	"net/http"
	"strings"

	"github.com/EdamAme-x/simple-obs-cli/internal/infra/httpget"
)

// DefaultURL is the upstream description; {ref} is a release tag (e.g. 5.6.3) or master.
const DefaultURL = "https://raw.githubusercontent.com/obsproject/obs-websocket/{ref}/docs/generated/protocol.json"

// Source implements usecase.ProtocolSource.
type Source struct {
	Client      *http.Client
	URLTemplate string // with {ref}; DefaultURL when empty
}

// Fetch downloads the description for version ("" or "latest" = master).
func (s Source) Fetch(ctx context.Context, version string) ([]byte, error) {
	ref := strings.TrimPrefix(version, "v")
	if ref == "" || ref == "latest" {
		ref = "master"
	}
	tpl := s.URLTemplate
	if tpl == "" {
		tpl = DefaultURL
	}
	return httpget.Get(ctx, s.Client, strings.ReplaceAll(tpl, "{ref}", ref), 8<<20)
}
