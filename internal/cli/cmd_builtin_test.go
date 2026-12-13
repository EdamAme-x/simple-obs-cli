package cli_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
)

func TestStatus(t *testing.T) {
	x := newH(t)
	s := decode[map[string]any](t, x.ok("status").Out)
	if s["obsVersion"] != "31.0.0" || s["scene"] != "Scene" || s["recording"] != true || s["fps"] != float64(60) || s["websocketVersion"] != "5.6.0" {
		t.Fatal(s)
	}
	x.fail(2, "status", "extra")
	x.OBS.Handle("GetStats", func(map[string]any) (any, int, string) { return nil, 500, "boom" })
	x.fail(4, "status")
}

func TestScene(t *testing.T) {
	x := newH(t)
	l := decode[map[string]any](t, x.ok("scene").Out)
	if l["current"] != "Scene" || len(l["scenes"].([]any)) != 2 {
		t.Fatal(l)
	}
	if r := x.ok("scene", "Scene", "2"); strings.TrimSpace(r.Out) != "switched to Scene 2" {
		t.Fatal(r.Out)
	}
	if d := decode[map[string]any](t, x.ok("scene", "Scene", "--json").Out); d["scene"] != "Scene" {
		t.Fatal(d)
	}
	x.fail(4, "scene", "Missing")
	x.OBS.Handle("GetSceneList", func(map[string]any) (any, int, string) { return nil, 500, "x" })
	x.fail(4, "scene")
}

func TestShot(t *testing.T) {
	x := newH(t)
	dir := t.TempDir()
	t.Chdir(dir)
	r := x.ok("shot")
	if b, _ := os.ReadFile(filepath.Join(dir, "screenshot.png")); !bytes.Equal(b, obstest.TinyPNG) || !strings.Contains(r.Out, "screenshot.png") {
		t.Fatal(r.Out)
	}
	x.ok("shot", "cam.JPG", "My", "Camera")
	if d := lastRequest(x).Data; d["sourceName"] != "My Camera" || d["imageFormat"] != "jpg" {
		t.Fatal(d)
	}
	x.ok("shot", "noext")
	if d := lastRequest(x).Data; d["imageFormat"] != "png" {
		t.Fatal(d)
	}
	j := decode[map[string]any](t, x.ok("shot", "a.png", "--json").Out)
	if j["format"] != "png" || j["bytes"] == float64(0) {
		t.Fatal(j)
	}
	x.fail(1, "shot", filepath.Join(dir, "no", "such", "dir.png"))
	x.OBS.Handle("GetSourceScreenshot", func(map[string]any) (any, int, string) { return nil, 600, "nope" })
	x.fail(4, "shot")
}

func TestEvents(t *testing.T) {
	x := newH(t)
	x.OBS.Event("SceneCreated", map[string]any{"sceneName": "A"})
	x.OBS.Event("CurrentProgramSceneChanged", map[string]any{"sceneName": "B"})
	x.OBS.Event("InputMuteStateChanged", nil)
	var out, errb bytes.Buffer
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int)
	go func() {
		done <- x.app(&out, &errb).Main(ctx, []string{"events", "current-program-scene-changed", "InputMuteStateChanged"})
	}()
	time.Sleep(300 * time.Millisecond)
	cancel()
	if code := <-done; code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	lines := jsonLines(t, out.String())
	if len(lines) != 2 || lines[0]["eventType"] != "CurrentProgramSceneChanged" || lines[1]["eventData"] != nil {
		t.Fatalf("%v", lines)
	}
	// The connection dropping ends the stream with an error.
	go func() { time.Sleep(200 * time.Millisecond); x.OBS.DropAll() }()
	if r := x.run("events"); r.Code != 1 {
		t.Fatalf("exit %d", r.Code)
	}
}

func TestVersion(t *testing.T) {
	x := newH(t)
	x.Version = "v1.2.3"
	x.Env["OBS_CLI_NO_UPDATE_NOTICE"] = "1"
	if r := x.ok("version"); r.Out != "v1.2.3\n" {
		t.Fatal(r.Out)
	}
	if v := decode[map[string]any](t, x.ok("version", "--json").Out); v["version"] != "v1.2.3" || v["platform"] == "" {
		t.Fatal(v)
	}
	x.fail(2, "version", "x")
}

func TestConfig(t *testing.T) {
	x := newH(t)
	p := filepath.Join(t.TempDir(), "sub", "c.toml")
	if r := x.ok("config", "path", "--config", p); strings.TrimSpace(r.Out) != p {
		t.Fatal(r.Out)
	}
	x.ok("config", "init", "--config", p)
	x.fail(1, "config", "init", "--config", p)
	r := x.ok("config", "--config", p)
	for _, w := range []string{"url:       " + x.OBS.URL + "  [env]", "password:  (none)", "timeout:   5s", "obs:       not found", "json:      false", "notice:    true"} {
		if !strings.Contains(r.Out, w) {
			t.Errorf("config lacks %q:\n%s", w, r.Out)
		}
	}
	if err := os.WriteFile(p, []byte("url=\"ws://127.0.0.1:1\"\npassword=\"x\"\njson=true\nupdate_notice=false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	delete(x.Env, "OBS_URL")
	c := decode[map[string]any](t, x.ok("config", "--config", p).Out)
	if c["url"] != "ws://127.0.0.1:1" || c["source"] != "config file" || c["passwordSet"] != true || c["json"] != true || c["updateNotice"] != false {
		t.Fatal(c)
	}
	x.Env["OBS_CLI_CONFIG"] = p
	if c := decode[map[string]any](t, x.ok("config").Out); c["configPath"] != p {
		t.Fatal(c)
	}
	delete(x.Env, "OBS_CLI_CONFIG")
	x.fail(2, "config", "bogus")
	x.fail(1, "config", "--timeout", "nope")
}

func TestConfigDetectsOBSSettings(t *testing.T) {
	x := newH(t)
	pw := obstest.New(t, "secret")
	f := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(f, []byte(`{"server_enabled":true,"server_port":`+strconv.Itoa(pw.Port)+`,"auth_required":true,"server_password":"secret"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	x.Local = []string{f}
	delete(x.Env, "OBS_URL")
	c := decode[map[string]any](t, x.ok("config", "--json").Out)
	if c["source"] != "obs settings" || c["passwordSet"] != true || c["obsSettings"].(map[string]any)["port"] != float64(pw.Port) {
		t.Fatal(c)
	}
	// Zero configuration: the detected port and password just work.
	x.ok("get-version")
	if len(pw.Requests()) == 0 {
		t.Fatal("did not use detected settings")
	}
}

func TestBrokenConfigFile(t *testing.T) {
	x := newH(t)
	p := filepath.Join(t.TempDir(), "c.toml")
	if err := os.WriteFile(p, []byte("url = ["), 0o600); err != nil {
		t.Fatal(err)
	}
	x.fail(1, "status", "--config", p)
	x.fail(1, "get-version", "--config", p)
	x.fail(1, "config", "--config", p)
	x.ok("config", "path", "--config", p)
	x.ok("version", "--config", p)
	x.ok("help", "--config", p)
	x.ok("--config", p)
	x.fail(1, "status", "--config", filepath.Join(t.TempDir(), "missing.toml"))
}
