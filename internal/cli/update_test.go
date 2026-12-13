package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/update"
)

// dist serves manifests like the "dist" branch on raw.githubusercontent.com.
func dist(t *testing.T, bin []byte, versions ...string) string {
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	sum := sha256.Sum256(bin)
	mux.HandleFunc("/bin", func(w http.ResponseWriter, r *http.Request) { w.Write(bin) })
	for i, v := range versions {
		m := &update.Manifest{Version: v, Assets: map[string]update.Asset{"test_arch": {URL: srv.URL + "/bin", SHA256: hex.EncodeToString(sum[:])}}}
		b := m.Encode()
		mux.HandleFunc("/versions/"+v+".json", func(w http.ResponseWriter, r *http.Request) { w.Write(b) })
		if i == len(versions)-1 {
			mux.HandleFunc("/manifest.json", func(w http.ResponseWriter, r *http.Request) { w.Write(b) })
		}
	}
	return srv.URL
}

func runUpdate(t *testing.T, version, target string, args ...string) result {
	t.Helper()
	var out, errb bytes.Buffer
	app := &App{Stdout: &out, Stderr: &errb, Version: version, Platform: "test_arch",
		Executable: func() (string, error) { return target, nil }}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	code := app.Main(ctx, append([]string{"update"}, args...))
	return result{code, out.String(), errb.String()}
}

func exe(t *testing.T) string {
	p := filepath.Join(t.TempDir(), "obs-cli")
	if err := os.WriteFile(p, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func content(t *testing.T, p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestUpdate(t *testing.T) {
	env(t)
	t.Setenv("OBS_CLI_DIST_URL", dist(t, []byte("new"), "v1.0.0", "v1.1.0"))
	target := exe(t)

	r := runUpdate(t, "v1.0.0", target, "--check")
	if r.code != 0 || r.stdout != "{\n  \"current\": \"v1.0.0\",\n  \"latest\": \"v1.1.0\",\n  \"updateAvailable\": true\n}\n" {
		t.Fatalf("%+v", r)
	}
	if content(t, target) != "old" {
		t.Fatal("--check modified the binary")
	}
	r = runUpdate(t, "v1.0.0", target)
	if r.code != 0 || r.stdout != "updated obs-cli v1.0.0 -> v1.1.0\n" || content(t, target) != "new" {
		t.Fatalf("%+v", r)
	}
}

func TestUpdateNoop(t *testing.T) {
	env(t)
	t.Setenv("OBS_CLI_DIST_URL", dist(t, []byte("new"), "v1.1.0"))
	target := exe(t)
	if r := runUpdate(t, "v1.1.0", target); r.stdout != "obs-cli v1.1.0 is up to date\n" || content(t, target) != "old" {
		t.Errorf("%+v", r)
	}
	if r := runUpdate(t, "v2.0.0", target); !strings.Contains(r.stdout, "not a release build") || content(t, target) != "old" {
		t.Errorf("newer than latest: %+v", r)
	}
	if r := runUpdate(t, "dev", target); !strings.Contains(r.stdout, "use --force") || content(t, target) != "old" {
		t.Errorf("dev: %+v", r)
	}
	if r := runUpdate(t, "dev", target, "--force"); r.code != 0 || content(t, target) != "new" {
		t.Errorf("--force: %+v", r)
	}
}

func TestUpdatePinnedVersion(t *testing.T) {
	env(t)
	t.Setenv("OBS_CLI_DIST_URL", dist(t, []byte("pinned"), "v1.0.0", "v1.1.0"))
	target := exe(t)
	r := runUpdate(t, "v1.1.0", target, "--to", "1.0.0")
	if r.code != 0 || r.stdout != "updated obs-cli v1.1.0 -> v1.0.0\n" || content(t, target) != "pinned" {
		t.Errorf("%+v", r)
	}
	if r := runUpdate(t, "v1.1.0", target, "--to", "v9.9.9"); r.code != 1 || !strings.Contains(r.stderr, "404") {
		t.Errorf("%+v", r)
	}
}

func TestUpdateErrors(t *testing.T) {
	env(t)
	target := exe(t)
	if r := runUpdate(t, "v1.0.0", target, "--bogus"); r.code != 2 {
		t.Errorf("%+v", r)
	}
	if r := runUpdate(t, "v1.0.0", target, "extra"); r.code != 2 {
		t.Errorf("%+v", r)
	}
	t.Setenv("OBS_CLI_DIST_URL", "http://example.invalid")
	if r := runUpdate(t, "v1.0.0", target); r.code != 1 || !strings.Contains(r.stderr, "non-https") {
		t.Errorf("%+v", r)
	}
	t.Setenv("OBS_CLI_DIST_URL", dist(t, []byte("new"), "v1.1.0"))
	var out, errb bytes.Buffer
	app := &App{Stdout: &out, Stderr: &errb, Version: "v1.0.0", Platform: "plan9_386"}
	if code := app.Main(context.Background(), []string{"update"}); code != 1 || !strings.Contains(errb.String(), "no build for plan9_386") {
		t.Errorf("%d %s", code, errb.String())
	}
	app = &App{Stdout: &out, Stderr: &errb, Version: "v1.0.0", Platform: "test_arch",
		Executable: func() (string, error) { return "", os.ErrNotExist }}
	if code := app.Main(context.Background(), []string{"update"}); code != 1 {
		t.Errorf("executable error ignored: %d", code)
	}
}
