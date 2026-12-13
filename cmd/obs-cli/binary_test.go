package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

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
