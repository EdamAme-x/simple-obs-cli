package releasesrc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/release"
)

func TestManifestURL(t *testing.T) {
	cases := map[[2]string]string{
		{"", ""}:                 DefaultBaseURL + "/manifest.json",
		{"https://m/", "latest"}: "https://m/manifest.json",
		{"https://m", "1.2.3"}:   "https://m/versions/v1.2.3.json",
		{"https://m", "v1.2.3"}:  "https://m/versions/v1.2.3.json",
	}
	for in, want := range cases {
		if got := ManifestURL(in[0], in[1]); got != want {
			t.Errorf("%v: %s", in, got)
		}
	}
}

func TestManifestAndDownload(t *testing.T) {
	bin := []byte("binary")
	sum := sha256.Sum256(bin)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/manifest.json":
			_, _ = w.Write([]byte(`{"version":"v1.0.0","assets":{"linux_amd64":{"url":"` + srv.URL + `/bin","sha256":"` + hex.EncodeToString(sum[:]) + `"}}}`))
		case "/versions/v0.1.0.json":
			_, _ = w.Write([]byte(`not json`))
		case "/bin":
			_, _ = w.Write(bin)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s := Source{Client: srv.Client(), BaseURL: srv.URL}
	ctx := context.Background()
	m, err := s.Manifest(ctx, "")
	if err != nil || m.Version != "v1.0.0" {
		t.Fatalf("%+v %v", m, err)
	}
	if _, err := s.Manifest(ctx, "0.1.0"); err == nil {
		t.Fatal("bad manifest accepted")
	}
	if _, err := s.Manifest(ctx, "9.9.9"); err == nil {
		t.Fatal("missing manifest accepted")
	}
	a, _ := m.Asset("linux_amd64")
	b, err := s.Download(ctx, a)
	if err != nil || string(b) != "binary" {
		t.Fatal(err)
	}
	a.SHA256 = strings.Repeat("0", 64)
	if _, err := s.Download(ctx, a); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatal(err)
	}
	if _, err := s.Download(ctx, release.Asset{URL: srv.URL + "/nope"}); err == nil {
		t.Fatal("404 accepted")
	}
}
