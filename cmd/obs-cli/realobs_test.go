package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRealOBS drives a real OBS Studio (see scripts/obs-headless.sh), set by
// OBS_CLI_REAL_OBS_HOME: the HOME whose OBS config holds the WebSocket port and
// password. obs-cli gets neither, so local auto-detection is tested too.
func TestRealOBS(t *testing.T) {
	obsHome := os.Getenv("OBS_CLI_REAL_OBS_HOME")
	if obsHome == "" {
		t.Skip("set OBS_CLI_REAL_OBS_HOME to run against a real OBS (scripts/obs-headless.sh)")
	}
	exe := buildBinary(t)
	dir := t.TempDir()
	env := []string{
		"HOME=" + obsHome, "XDG_CONFIG_HOME=" + filepath.Join(obsHome, ".config"),
		"OBS_CLI_CACHE_DIR=" + filepath.Join(dir, "cache"), "OBS_CLI_NO_UPDATE_NOTICE=1",
		"OBS_URL=", "OBS_PASSWORD=",
	}
	ok := func(args ...string) string {
		t.Helper()
		r := execute(t, exe, env, args...)
		if r.code != 0 {
			t.Fatalf("obs-cli %q: exit %d\n%s%s", args, r.code, r.out, r.err)
		}
		return r.out
	}
	value := func(args ...string) map[string]any {
		t.Helper()
		var m map[string]any
		if err := json.Unmarshal([]byte(ok(append(args, "--json")...)), &m); err != nil {
			t.Fatalf("obs-cli %q: %v", args, err)
		}
		return m
	}
	scene := fmt.Sprintf("e2e-%d", time.Now().UnixNano())

	st := value("status")
	if st["obsVersion"] == "" || st["websocketVersion"] == "" || st["scene"] == "" {
		t.Fatalf("status: %v", st)
	}
	t.Logf("OBS %v, obs-websocket %v", st["obsVersion"], st["websocketVersion"])
	// Requests with every argument form.
	value("create-scene", "--scene-name", scene)
	// Typing the arguments cached the protocol of the connected OBS.
	if _, err := os.Stat(filepath.Join(dir, "cache", "protocol", "v"+st["websocketVersion"].(string)+".bin")); err != nil {
		t.Errorf("protocol cache: %v", err)
	}
	t.Cleanup(func() { execute(t, exe, env, "remove-scene", "sceneName="+scene) })
	ok("scene", scene)
	if cur := value("scene")["current"]; cur != scene {
		t.Fatalf("current scene %v, want %s", cur, scene)
	}
	in := value("create-input", "sceneName="+scene, "inputName="+scene+"-color", "inputKind=color_source_v3",
		`inputSettings:={"color":4278190335,"width":640,"height":360}`)
	if in["sceneItemId"] == nil {
		t.Fatalf("create-input: %v", in)
	}
	items := value("get-scene-item-list", scene)["sceneItems"].([]any)
	if len(items) != 1 {
		t.Fatalf("scene items: %v", items)
	}
	ok("set-scene-item-enabled", "--scene-name="+scene, "--scene-item-id", fmt.Sprint(in["sceneItemId"]), "--scene-item-enabled", "false")
	if en := value("get-scene-item-enabled", "sceneName="+scene, fmt.Sprint("sceneItemId=", in["sceneItemId"])); en["sceneItemEnabled"] != false {
		t.Fatalf("enabled: %v", en)
	}

	// Nested settings: changing font.size keeps font.face and the other values.
	text := scene + "-text"
	value("create-input", "--scene-name", scene, "--input-name", text, "--input-kind", "text_ft2_source_v2",
		`inputSettings:={"text":"Hi","font":{"face":"Sans","size":48,"style":"Bold"}}`)
	ok("set-input-settings", text, "inputSettings.font.size=96", "--input-settings.text", "Changed")
	set := value("get-input-settings", text)["inputSettings"].(map[string]any)
	if font := set["font"].(map[string]any); font["face"] != "Sans" || font["size"] != float64(96) || font["style"] != "Bold" || set["text"] != "Changed" {
		t.Fatalf("nested settings: %v", set)
	}
	value("create-source-filter", "--source-name", text, "--filter-name", "cc", "--filter-kind", "color_filter_v2", `filterSettings:={"opacity":0.5}`)
	ok("set-source-filter-settings", text, "cc", "filterSettings.brightness=0.2")
	if fs := value("get-source-filter", text, "cc")["filterSettings"].(map[string]any); fs["opacity"] != 0.5 || fs["brightness"] != 0.2 {
		t.Fatalf("filter settings: %v", fs)
	}
	ok("set-scene-item-transform", "sceneName="+scene, fmt.Sprint("sceneItemId=", in["sceneItemId"]), "sceneItemTransform.rotation=15", "sceneItemTransform.positionX=200")
	tr := value("get-scene-item-transform", scene, fmt.Sprint(in["sceneItemId"]))["sceneItemTransform"].(map[string]any)
	if tr["rotation"] != float64(15) || tr["positionX"] != float64(200) {
		t.Fatalf("transform: %v", tr)
	}

	// Screenshot: a real PNG of the scene.
	png := filepath.Join(dir, "shot.png")
	ok("shot", png)
	if b, err := os.ReadFile(png); err != nil || !bytes.HasPrefix(b, []byte("\x89PNG")) {
		t.Fatalf("screenshot: %v", err)
	}

	// Events: a scene switch arrives as one JSON line.
	ev := exec.Command(exe, "events", "CurrentProgramSceneChanged")
	ev.Env = append(os.Environ(), env...)
	stdout, err := ev.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := ev.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ev.Process.Kill(); _ = ev.Wait() })
	lines := make(chan string, 8)
	go func() {
		s := bufio.NewScanner(stdout)
		for s.Scan() {
			lines <- s.Text()
		}
	}()
	time.Sleep(time.Second) // subscribed
	ok("scene", st["scene"].(string))
	// The event fires when the transition ends; an earlier switch's may come first.
	want := fmt.Sprintf(`"sceneName":%q`, st["scene"])
	for deadline := time.After(10 * time.Second); ; {
		select {
		case l := <-lines:
			if !strings.Contains(l, `"eventType":"CurrentProgramSceneChanged"`) {
				t.Fatalf("event: %s", l)
			}
			if !strings.Contains(l, want) {
				t.Logf("earlier event: %s", l)
				continue
			}
		case <-deadline:
			t.Fatal("no CurrentProgramSceneChanged event")
		}
		break
	}

	// Recording produces a file.
	ok("start-record")
	time.Sleep(2 * time.Second)
	if rs := value("get-record-status"); rs["outputActive"] != true {
		t.Fatalf("record status: %v", rs)
	}
	out := value("stop-record")["outputPath"].(string)
	t.Cleanup(func() { _ = os.Remove(out) })
	for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(200 * time.Millisecond) { // OBS finishes the file in the background
		if fi, err := os.Stat(out); err == nil && fi.Size() > 0 {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("recording %s: %v", out, err)
		}
	}

	// One RequestBatch, frame-timed, with Sleep (only valid inside batches).
	var results []map[string]any
	if err := json.Unmarshal([]byte(ok("batch", "--execution-type", "serial-frame", "--json",
		"get-version", "sleep sleepFrames=2", "get-current-program-scene")), &results); err != nil {
		t.Fatal(err)
	}
	if len(results) != 3 || results[2]["responseData"].(map[string]any)["sceneName"] != st["scene"] {
		t.Fatalf("batch: %v", results)
	}
	r := execute(t, exe, env, "batch", "--halt-on-failure", "--json", "set-current-program-scene sceneName=no-such-"+scene, "get-version")
	if err := json.Unmarshal([]byte(r.out), &results); r.code != 4 || err != nil || len(results) != 1 {
		t.Errorf("failing batch: exit %d, %d results (halt on failure)\n%s", r.code, len(results), r.err)
	}

	// Raw messages: a Request and a Reidentify.
	var raw map[string]any
	if err := json.Unmarshal([]byte(ok("raw", `{"op":6,"d":{"requestType":"GetVersion"}}`, "--json")), &raw); err != nil || raw["op"] != float64(7) {
		t.Fatalf("raw: %v %v", raw, err)
	}
	if err := json.Unmarshal([]byte(ok("raw", "3", `{"eventSubscriptions":65536}`, "--json")), &raw); err != nil || raw["op"] != float64(2) {
		t.Fatalf("raw reidentify: %v %v", raw, err)
	}

	// High-volume events are subscribed when named.
	meters := exec.Command(exe, "events", "InputVolumeMeters")
	meters.Env = append(os.Environ(), env...)
	mout, err := meters.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := meters.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = meters.Process.Kill(); _ = meters.Wait() })
	got := make(chan string, 1)
	go func() {
		s := bufio.NewScanner(mout)
		if s.Scan() {
			got <- s.Text()
		}
	}()
	select {
	case l := <-got:
		if !strings.Contains(l, `"eventType":"InputVolumeMeters"`) {
			t.Fatalf("meters: %s", l)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no InputVolumeMeters event")
	}

	// Failures map to exit codes.
	for _, c := range []struct {
		code int
		env  []string
		args []string
	}{
		{4, nil, []string{"scene", "no-such-scene-" + scene}},
		{2, nil, []string{"NoSuchRequestEver"}},         // not in OBS's availableRequests
		{2, nil, []string{"call", "NoSuchRequestEver"}}, // sent as is: OBS answers 204 (unknown request type)
		{3, []string{"OBS_PASSWORD=wrong"}, []string{"status"}},
		{2, nil, []string{"create-scene", "--no-such-field", "x"}},
	} {
		if r := execute(t, exe, append(env, c.env...), c.args...); r.code != c.code {
			t.Errorf("%q: exit %d, want %d\n%s", c.args, r.code, c.code, r.err)
		}
	}
}
