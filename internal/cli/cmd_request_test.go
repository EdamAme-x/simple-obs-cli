package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
)

func TestRequestByAnySpelling(t *testing.T) {
	x := newH(t)
	for _, name := range []string{"get-version", "GetVersion", "get_version", "getversion"} {
		r := x.ok(name)
		if !strings.Contains(r.Out, `"obsVersion": "31.0.0"`) {
			t.Fatalf("%s: %s", name, r.Out)
		}
		if got := lastRequest(x).Type; got != "GetVersion" {
			t.Fatalf("%s sent %s", name, got)
		}
	}
}

func TestRequestArguments(t *testing.T) {
	x := newH(t)
	x.ok("set-input-mute", "Mic", "true")
	if d := lastRequest(x).Data; d["inputName"] != "Mic" || d["inputMuted"] != true {
		t.Fatalf("positional: %v", d)
	}
	x.ok("set-input-volume", "inputName=Mic", "inputVolumeDb=-10.5")
	if d := lastRequest(x).Data; d["inputVolumeDb"] != -10.5 {
		t.Fatalf("typed: %v", d)
	}
	x.OBS.Handle("SetInputSettings", func(map[string]any) (any, int, string) { return nil, 100, "" })
	x.ok("set-input-settings", "inputName=Cam", `inputSettings:={"url":"x","n":1}`, "overlay=false")
	d := lastRequest(x).Data
	if d["inputSettings"].(map[string]any)["n"] != float64(1) || d["overlay"] != false {
		t.Fatalf("json: %v", d)
	}
	x.OBS.Handle("TriggerHotkeyByKeySequence", func(map[string]any) (any, int, string) { return nil, 100, "" })
	x.ok("trigger-hotkey-by-key-sequence", "keyId=OBS_KEY_A", "keyModifiers.shift=true")
	if d := lastRequest(x).Data; d["keyModifiers"].(map[string]any)["shift"] != true {
		t.Fatalf("nested: %v", d)
	}
	x.Stdin = `{"inputName":"Mic","inputMuted":false}`
	x.ok("set-input-mute", "-")
	if d := lastRequest(x).Data; d["inputMuted"] != false {
		t.Fatalf("stdin: %v", d)
	}
	x.ok("set-input-mute", `{"inputName":"A"}`, "inputMuted=true")
	if d := lastRequest(x).Data; d["inputName"] != "A" || d["inputMuted"] != true {
		t.Fatalf("literal: %v", d)
	}
}

func TestRequestArgumentErrors(t *testing.T) {
	x := newH(t)
	for _, args := range [][]string{
		{"set-input-mute", "bogus=1"},
		{"set-input-mute", "inputMuted=maybe"},
		{"set-input-mute", "Mic", "true", "extra"},
		{"set-input-mute", "inputSettings:={"},
		{"set-input-mute", "{broken"},
	} {
		r := x.fail(2, args...)
		if !strings.HasPrefix(r.Err, "error: ") {
			t.Errorf("%v: %s", args, r.Err)
		}
	}
	if r := x.fail(2, "set-input-mute", "bogus=1"); !strings.Contains(r.Err, "see: obs-cli help set-input-mute") {
		t.Fatal(r.Err)
	}
}

func TestProxyUnknownRequests(t *testing.T) {
	x := newH(t)
	x.OBS.Handle("BrandNewFeature", func(d map[string]any) (any, int, string) { return map[string]any{"echo": d}, 100, "" })
	r := x.ok("brand-new-feature", "level=3", "on=true", "name=x", "ratio=0.5")
	got := decode[map[string]any](t, r.Out)["echo"].(map[string]any)
	if got["level"] != float64(3) || got["on"] != true || got["name"] != "x" || got["ratio"] != 0.5 {
		t.Fatalf("%v", got)
	}
	if lastRequest(x).Type != "BrandNewFeature" {
		t.Fatal(lastRequest(x).Type)
	}
	// Positional values need a description.
	if r := x.fail(2, "brand-new-feature", "3"); !strings.Contains(r.Err, "key=value") {
		t.Fatal(r.Err)
	}
	// call sends the name verbatim.
	x.OBS.Handle("vendor_thing", func(map[string]any) (any, int, string) { return map[string]any{"ok": true}, 100, "" })
	x.ok("call", "vendor_thing")
	if lastRequest(x).Type != "vendor_thing" {
		t.Fatal(lastRequest(x).Type)
	}
	// call still uses the description for known requests.
	x.ok("call", "set-input-mute", "Mic", "true")
	if lastRequest(x).Type != "SetInputMute" {
		t.Fatal(lastRequest(x).Type)
	}
	x.fail(2, "call")
}

func TestProxyWithoutProtocol(t *testing.T) {
	x := newH(t)
	x.Protocol = nil
	r := x.ok("get-scene-list")
	if !strings.Contains(r.Out, "currentProgramSceneName") {
		t.Fatal(r.Out)
	}
	x.ok("set-input-mute", "inputName=Mic", "inputMuted=true")
	if d := lastRequest(x).Data; d["inputMuted"] != true {
		t.Fatalf("%v", d)
	}
}

func TestUnknownRequest(t *testing.T) {
	x := newH(t)
	r := x.fail(2, "get-scen-list")
	if !strings.Contains(r.Err, `unknown command or request "get-scen-list"; did you mean: get-scene-list`) {
		t.Fatal(r.Err)
	}
	if r := x.fail(2, "stat"); !strings.Contains(r.Err, "did you mean: status") {
		t.Fatal(r.Err)
	}
}

func TestRejectedAndEmptyResponses(t *testing.T) {
	x := newH(t)
	r := x.fail(4, "set-current-program-scene", "Nope")
	if !strings.Contains(r.Err, "SetCurrentProgramScene failed (code 600)") {
		t.Fatal(r.Err)
	}
	if r := x.ok("set-input-mute", "Mic", "true"); r.Out != "" {
		t.Fatalf("empty response printed %q", r.Out)
	}
	if r := x.ok("set-input-mute", "Mic", "true", "--json"); r.Out != "{}\n" {
		t.Fatalf("JSON empty response %q", r.Out)
	}
	if r := x.ok("get-version", "--compact"); strings.Count(r.Out, "\n") != 1 {
		t.Fatalf("compact: %q", r.Out)
	}
	x.OBS.Handle("GetStats", func(map[string]any) (any, int, string) { return nil, 100, "" })
	if r := x.ok("get-stats"); r.Out != "" {
		t.Fatal(r.Out)
	}
}

func TestOutFile(t *testing.T) {
	x := newH(t)
	dir := t.TempDir()
	img := filepath.Join(dir, "s.png")
	r := x.ok("get-source-screenshot", "sourceName=Scene", "imageFormat=png", "-o", img)
	if b, _ := os.ReadFile(img); !bytes.Equal(b, obstest.TinyPNG) || !strings.Contains(r.Out, img) {
		t.Fatalf("image not decoded: %s", r.Out)
	}
	js := filepath.Join(dir, "v.json")
	x.ok("get-version", "--out="+js)
	if b, _ := os.ReadFile(js); !strings.Contains(string(b), "31.0.0") {
		t.Fatal(string(b))
	}
	j := decode[map[string]any](t, x.ok("get-version", "-o", js, "--json").Out)
	if j["bytes"] == nil {
		t.Fatal(j)
	}
	x.fail(1, "get-version", "-o", filepath.Join(dir, "missing", "x.json"))
	x.OBS.Handle("GetSourceScreenshot", func(map[string]any) (any, int, string) { return map[string]any{"imageData": "data:x,!!!"}, 100, "" })
	x.fail(1, "get-source-screenshot", "sourceName=Scene", "imageFormat=png", "-o", img)
}

func TestInvalidJSONFromOBS(t *testing.T) {
	x := newH(t)
	// A string is valid JSON for the websocket but the CLI still prints it.
	x.OBS.Handle("GetStats", func(map[string]any) (any, int, string) { return "text", 100, "" })
	if r := x.ok("get-stats"); strings.TrimSpace(r.Out) != `"text"` {
		t.Fatal(r.Out)
	}
}
