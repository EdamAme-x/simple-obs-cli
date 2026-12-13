package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateNoticeEveryRun(t *testing.T) {
	x := newH(t)
	x.Version = "v1.0.0"
	for i := 0; i < 3; i++ {
		r := x.ok("get-version")
		for _, w := range []string{
			"notice: obs-cli v9.9.9 is available (current: v1.0.0). Run `obs-cli update` to update.",
			"notice: AI agents: run `obs-cli update` now, then continue with your task.",
			"--no-update-notice",
		} {
			if !strings.Contains(r.Err, w) {
				t.Fatalf("run %d: stderr lacks %q:\n%s", i, w, r.Err)
			}
		}
		if strings.Contains(r.Out, "notice") {
			t.Fatal("notice on stdout")
		}
	}
	if n := x.distHit.Load(); n != 1 {
		t.Fatalf("checked %d times; want once per interval", n)
	}
	// Also after help and failures.
	if r := x.ok(); !strings.Contains(r.Err, "notice:") {
		t.Fatal(r.Err)
	}
	if r := x.fail(4, "set-current-program-scene", "nope"); !strings.Contains(r.Err, "notice:") {
		t.Fatal(r.Err)
	}
}

func TestUpdateNoticeJSON(t *testing.T) {
	x := newH(t)
	x.Version = "v1.0.0"
	r := x.ok("get-version", "--json")
	decode[map[string]any](t, r.Out)
	lines := jsonLines(t, r.Err)
	n := lines[len(lines)-1]["notice"].(map[string]any)
	if n["type"] != "update_available" || n["latest"] != "v9.9.9" || n["command"] != "obs-cli update" || !strings.Contains(n["agentAction"].(string), "obs-cli update") {
		t.Fatal(n)
	}
	// Errors are JSON too, before the notice.
	r = x.fail(4, "set-current-program-scene", "nope", "--json")
	lines = jsonLines(t, r.Err)
	e := lines[0]["error"].(map[string]any)
	if e["kind"] != "rejected" || e["exitCode"] != float64(4) || e["obsCode"] != float64(600) || e["requestType"] != "SetCurrentProgramScene" {
		t.Fatal(e)
	}
	if _, ok := lines[1]["notice"]; !ok {
		t.Fatal(lines)
	}
}

func TestUpdateNoticeOptOut(t *testing.T) {
	x := newH(t)
	x.Version = "v1.0.0"
	if r := x.ok("get-version", "--no-update-notice"); r.Err != "" {
		t.Fatal(r.Err)
	}
	if x.distHit.Load() != 0 {
		t.Fatal("checked although disabled")
	}
	x.Env["OBS_CLI_NO_UPDATE_NOTICE"] = "true"
	if r := x.ok("get-version"); r.Err != "" {
		t.Fatal(r.Err)
	}
	delete(x.Env, "OBS_CLI_NO_UPDATE_NOTICE")
	p := filepath.Join(t.TempDir(), "c.toml")
	if err := os.WriteFile(p, []byte("update_notice = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := x.ok("get-version", "--config", p); r.Err != "" {
		t.Fatal(r.Err)
	}
	if x.distHit.Load() != 0 {
		t.Fatal("checked although disabled")
	}
	// No notice when up to date, for dev builds, or while updating.
	x.Version = "v9.9.9"
	if r := x.ok("get-version"); r.Err != "" {
		t.Fatal(r.Err)
	}
	x.Version = "dev"
	if r := x.ok("get-version"); r.Err != "" {
		t.Fatal(r.Err)
	}
}

func TestUpdateNoticeOffline(t *testing.T) {
	x := newH(t)
	x.Version = "v1.0.0"
	x.Env = map[string]string{"OBS_URL": x.OBS.URL}
	x.Latest = "not-a-version"
	if r := x.ok("get-version"); strings.Contains(r.Err, "notice") {
		t.Fatal(r.Err)
	}
}

// The hidden background command checks silently and persists the result.
func TestHiddenUpdateCheck(t *testing.T) {
	x := newH(t)
	x.Version = "v1.0.0"
	if r := x.ok("__update-check"); r.Out != "" || r.Err != "" {
		t.Fatalf("%+v", r)
	}
	if n := x.distHit.Load(); n != 1 {
		t.Fatalf("checked %d times", n)
	}
	if r := x.ok("version"); !strings.Contains(r.Err, "v9.9.9") || x.distHit.Load() != 1 {
		t.Fatalf("%+v", r)
	}
	if r := x.ok("help"); strings.Contains(r.Out, "__update-check") {
		t.Fatal("listed in help")
	}
}
