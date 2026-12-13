package cli_test

import (
	"bytes"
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
	"sync/atomic"
	"testing"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/cli"
	"github.com/EdamAme-x/simple-obs-cli/internal/domain/release"
	"github.com/EdamAme-x/simple-obs-cli/internal/domain/updatecheck"
	"github.com/EdamAme-x/simple-obs-cli/internal/infra/filecache"
	"github.com/EdamAme-x/simple-obs-cli/internal/infra/obslocal"
	"github.com/EdamAme-x/simple-obs-cli/internal/infra/obsws"
	"github.com/EdamAme-x/simple-obs-cli/internal/infra/protocolsrc"
	"github.com/EdamAme-x/simple-obs-cli/internal/infra/releasesrc"
	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

// h is an end-to-end harness: the real CLI and infrastructure against a fake
// obs-websocket server, a fake protocol host and a fake release host.
type h struct {
	t        testing.TB
	OBS      *obstest.Server
	Env      map[string]string
	Version  string
	Latest   string // version served by the release host
	Bin      []byte // binary served by the release host
	Exe      string // file `update` replaces
	Cache    string
	Home     string
	Stdin    string
	Protocol []byte // served for every ref; nil = 404
	protoHit atomic.Int32
	distHit  atomic.Int32
	proto    *httptest.Server
	dist     *httptest.Server
	Local    []string // obs settings paths
}

func newH(t testing.TB) *h {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	t.Setenv("LocalAppData", filepath.Join(home, "LocalAppData"))
	x := &h{t: t, OBS: obstest.New(t, ""), Version: "dev", Latest: "v9.9.9", Bin: []byte("new binary"),
		Home: home, Cache: filepath.Join(home, "cache"), Protocol: obstest.ProtocolJSON, Local: []string{}}
	x.Env = map[string]string{"OBS_URL": x.OBS.URL, "OBS_TIMEOUT": "5s"}
	x.Exe = filepath.Join(home, "obs-cli")
	if err := os.WriteFile(x.Exe, []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	x.proto = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		x.protoHit.Add(1)
		if x.Protocol == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(x.Protocol)
	}))
	t.Cleanup(x.proto.Close)
	x.dist = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		x.distHit.Add(1)
		switch {
		case r.URL.Path == "/manifest.json":
			_, _ = w.Write(x.manifest(x.Latest))
		case strings.HasPrefix(r.URL.Path, "/versions/"):
			_, _ = w.Write(x.manifest(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/versions/"), ".json")))
		case r.URL.Path == "/bin":
			_, _ = w.Write(x.Bin)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(x.dist.Close)
	return x
}

func (x *h) manifest(v string) []byte {
	sum := sha256.Sum256(x.Bin)
	return (&release.Manifest{Version: v, Assets: map[string]release.Asset{
		release.Platform(runtime.GOOS, runtime.GOARCH): {URL: x.dist.URL + "/bin", SHA256: hex.EncodeToString(sum[:])},
	}}).Encode()
}

func (x *h) app(stdout, stderr *bytes.Buffer) *cli.App {
	httpc := x.proto.Client()
	rel := releasesrc.Source{Client: httpc, BaseURL: x.dist.URL}
	cache := filecache.Dir{Path: x.Cache}
	platform := release.Platform(runtime.GOOS, runtime.GOARCH)
	return &cli.App{
		Stdin: strings.NewReader(x.Stdin), Stdout: stdout, Stderr: stderr,
		Getenv:     func(k string) string { return x.Env[k] },
		Version:    x.Version,
		Platform:   platform,
		Executable: func() (string, error) { return x.Exe, nil },
		CacheDir:   x.Cache,
		Connector:  &usecase.Connector{Dialer: obsws.Dialer{}, Local: obslocal.Detector{Paths: x.Local}},
		Protocols: &usecase.ProtocolService{Source: protocolsrc.Source{Client: httpc, URLTemplate: x.proto.URL + "/{ref}/protocol.json"},
			Cache: cache, Now: time.Now, LatestTTL: time.Hour, FetchTimeout: 5 * time.Second},
		Updater:  &usecase.Updater{Releases: rel, Replacer: fileReplacer{}, Platform: platform},
		Notifier: &usecase.Notifier{Releases: rel, Cache: cache, Now: time.Now, Policy: updatecheck.DefaultPolicy, CheckTimeout: 5 * time.Second, Grace: 5 * time.Second},
	}
}

// fileReplacer writes the binary without selfupdate's rename dance.
type fileReplacer struct{}

func (fileReplacer) Replace(target string, b []byte) error { return os.WriteFile(target, b, 0o755) }

type result struct {
	Out, Err string
	Code     int
}

func (x *h) run(args ...string) result {
	x.t.Helper()
	var out, errb bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	code := x.app(&out, &errb).Main(ctx, args)
	return result{out.String(), errb.String(), code}
}

// ok runs and requires exit code 0.
func (x *h) ok(args ...string) result {
	x.t.Helper()
	r := x.run(args...)
	if r.Code != 0 {
		x.t.Fatalf("obs-cli %v: exit %d\nstdout: %s\nstderr: %s", args, r.Code, r.Out, r.Err)
	}
	return r
}

// fail runs and requires the exit code.
func (x *h) fail(code int, args ...string) result {
	x.t.Helper()
	r := x.run(args...)
	if r.Code != code {
		x.t.Fatalf("obs-cli %v: exit %d, want %d\nstdout: %s\nstderr: %s", args, r.Code, code, r.Out, r.Err)
	}
	return r
}

func decode[T any](t testing.TB, s string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, s)
	}
	return v
}

// jsonLines decodes every stderr line, failing on non-JSON.
func jsonLines(t *testing.T, s string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		if l == "" {
			continue
		}
		out = append(out, decode[map[string]any](t, l))
	}
	return out
}

func lastRequest(x *h) obstest.Request {
	r := x.OBS.Requests()
	if len(r) == 0 {
		x.t.Fatal("no requests")
	}
	return r[len(r)-1]
}

func newPwServer(t testing.TB) string { return obstest.New(t, "pw").URL }

// upstreamOrFixture returns the real protocol.json when OBS_CLI_UPSTREAM_PROTOCOL
// is set (realistic benchmarks), else the small fixture.
func upstreamOrFixture(t testing.TB) []byte {
	if p := os.Getenv("OBS_CLI_UPSTREAM_PROTOCOL"); p != "" {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	return obstest.ProtocolJSON
}
