package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
)

// buildBinary compiles the real binary once per test run.
func buildBinary(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("builds the binary")
	}
	exe := filepath.Join(t.TempDir(), "obs-cli")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	out, err := exec.Command("go", "build", "-ldflags", "-X main.version=v1.2.3", "-o", exe, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return exe
}

type run struct {
	out, err string
	code     int
}

func execute(t *testing.T, exe string, env []string, args ...string) run {
	t.Helper()
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), env...)
	var o, e strings.Builder
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return run{o.String(), e.String(), code}
}

// The shipped binary: help without arguments, real exit codes, real OBS traffic.
func TestBinary(t *testing.T) {
	exe := buildBinary(t)
	home := t.TempDir()
	obs := obstest.New(t, "")
	env := []string{
		"HOME=" + home, "USERPROFILE=" + home, "XDG_CONFIG_HOME=" + filepath.Join(home, "cfg"),
		"AppData=" + filepath.Join(home, "cfg"), "OBS_CLI_CACHE_DIR=" + filepath.Join(home, "cache"),
		"OBS_CLI_NO_UPDATE_NOTICE=1", "OBS_CLI_PROTOCOL_URL=http://127.0.0.1:1/{ref}", "OBS_URL=" + obs.URL,
	}
	r := execute(t, exe, env)
	if r.code != 0 || !strings.HasPrefix(r.out, "obs-cli v1.2.3 - Simple CLI for OBS Studio") || !strings.Contains(r.out, "Commands:") {
		t.Fatalf("%+v", r)
	}
	if r := execute(t, exe, env, "version"); r.out != "v1.2.3\n" {
		t.Fatalf("%+v", r)
	}
	if r := execute(t, exe, env, "--json", "get-version"); r.code != 0 || !strings.Contains(r.out, `"obsVersion":"31.0.0"`) {
		t.Fatalf("%+v", r)
	}
	if r := execute(t, exe, env, "status", "extra"); r.code != 2 {
		t.Fatalf("%+v", r)
	}
	if r := execute(t, exe, env, "scene", "nope"); r.code != 4 {
		t.Fatalf("%+v", r)
	}
	if r := execute(t, exe, append(env, "OBS_URL=ws://127.0.0.1:1"), "status"); r.code != 3 || !strings.Contains(r.err, "hint:") {
		t.Fatalf("%+v", r)
	}
	if r := execute(t, exe, env, "config", "temp"); r.code != 0 || !strings.Contains(r.out, "--config") {
		t.Fatalf("%+v", r)
	} else {
		_ = os.RemoveAll(filepath.Dir(strings.SplitN(r.out, "\n", 2)[0]))
	}
}

// The update check runs in a detached process: the first run does not wait
// for the manifest, and a later run shows the notice.
func TestBinaryBackgroundUpdateCheck(t *testing.T) {
	exe := buildBinary(t)
	hits := make(chan struct{}, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits <- struct{}{}
		time.Sleep(300 * time.Millisecond) // a slow network must not slow the command
		fmt.Fprint(w, `{"version":"v9.9.9","assets":{"linux_amd64":{"url":"https://example.com/x","sha256":"`+strings.Repeat("a", 64)+`"}}}`)
	}))
	t.Cleanup(srv.Close)
	home := t.TempDir()
	cache := filepath.Join(home, "cache")
	env := []string{
		"HOME=" + home, "USERPROFILE=" + home, "XDG_CONFIG_HOME=" + filepath.Join(home, "cfg"),
		"AppData=" + filepath.Join(home, "cfg"), "OBS_CLI_CACHE_DIR=" + cache,
		"OBS_CLI_DIST_URL=" + srv.URL, "OBS_CLI_NO_UPDATE_NOTICE=",
	}
	start := time.Now()
	if r := execute(t, exe, env, "version"); r.code != 0 || strings.Contains(r.err, "v9.9.9") {
		t.Fatalf("%+v", r)
	}
	if d := time.Since(start); d > 250*time.Millisecond {
		t.Errorf("first run waited %v for the update check", d)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		r := execute(t, exe, env, "version")
		if strings.Contains(r.err, "v9.9.9") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no notice after the background check: %+v", r)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if n := len(hits); n != 1 {
		t.Errorf("manifest fetched %d times, want 1 (the lease prevents duplicate checks)", n)
	}
	if r := execute(t, exe, env, "__update-check"); r.code != 0 || r.out != "" || r.err != "" {
		t.Fatalf("hidden command: %+v", r)
	}
	if r := execute(t, exe, env, "help"); strings.Contains(r.out, "__update-check") {
		t.Fatal("hidden command listed in help")
	}
}
