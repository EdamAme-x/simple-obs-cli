package cli_test

import (
	"strings"
	"testing"
)

func TestNoArgsPrintsHelp(t *testing.T) {
	x := newH(t)
	r := x.ok()
	for _, want := range []string{
		"obs-cli dev - Simple CLI for OBS Studio",
		"Usage:", "Commands:", "Requests:", "Flags:", "Environment:", "Output:", "Exit codes: 0 success, 1 error, 2 invalid command line, 3 cannot connect to OBS, 4 OBS rejected the request",
		"status", "scene [name]", "shot [file] [source]", "events [names...]", "call <RequestType> [args]",
		"config [init|path|temp]", "update [--check|--force|--to V]", "version", "help [topic]",
		"--url URL", "--password PASSWORD", "--timeout TIMEOUT", "--config CONFIG", "-o, --out OUT", "--compact", "--json", "--no-update-notice", "-h, --help",
		"OBS_URL", "OBS_CLI_JSON=1", "OBS_CLI_NO_UPDATE_NOTICE=1", "OBS_CLI_CACHE_DIR", "OBS_CLI_PROTOCOL_URL", "OBS_CLI_DIST_URL",
		"Requests (protocol latest, download)", "get-scene-list", "set-input-mute",
		"Setup: in OBS, enable Tools > WebSocket Server Settings",
	} {
		if !strings.Contains(r.Out, want) {
			t.Errorf("help lacks %q", want)
		}
	}
	if r.Err != "" {
		t.Errorf("stderr: %s", r.Err)
	}
	// Equivalent spellings.
	for _, args := range [][]string{{"help"}, {"--help"}, {"-h"}} {
		if got := x.ok(args...).Out; got != strings.Replace(r.Out, "download)", "cache)", 1) {
			t.Errorf("%v differs from no-args help", args)
		}
	}
	for _, l := range strings.Split(r.Out, "\n") {
		if strings.HasSuffix(l, " ") {
			t.Errorf("trailing space: %q", l)
		}
	}
}

func TestHelpOffline(t *testing.T) {
	x := newH(t)
	x.Protocol = nil
	r := x.ok()
	if !strings.Contains(r.Out, "The request list is unavailable") || !strings.Contains(r.Out, "Commands:") {
		t.Fatal(r.Out)
	}
	r = x.fail(2, "help", "get-scene-list")
	if !strings.Contains(r.Err, "unavailable") {
		t.Fatal(r.Err)
	}
	if r := x.ok("help", "requests"); !strings.Contains(r.Out, "unavailable") {
		t.Fatal(r.Out)
	}
	if r := x.ok("help", "events"); !strings.Contains(r.Out, "unavailable") {
		t.Fatal(r.Out)
	}
	if r := x.ok("help", "ai"); !strings.Contains(r.Out, "unavailable") || !strings.Contains(r.Out, "# obs-cli reference for AI agents") {
		t.Fatal(r.Out)
	}
}

func TestHelpUsesLastServerVersion(t *testing.T) {
	x := newH(t)
	x.ok("get-version") // remembers obs-websocket 5.6.0
	x.ok()              // cached v5.6.0
	r := x.ok()
	if !strings.Contains(r.Out, "Requests (protocol v5.6.0, cache)") {
		t.Fatal(r.Out)
	}
}

func TestHelpTopics(t *testing.T) {
	x := newH(t)
	cases := map[string][]string{
		"scene":                          {"Usage: obs-cli scene [name]", "List scenes", "Examples:", "Global flags"},
		"get-scene-list":                 {"get-scene-list  (GetSceneList, category: scenes", "Returns:", "currentProgramSceneName", "Example:\n  obs-cli get-scene-list"},
		"SetInputMute":                   {"Arguments:", "inputName", "(optional)", "inputMuted", "Boolean", "(required)", "Example:\n  obs-cli set-input-mute inputName=... inputMuted=true"},
		"set_input_settings":             {"inputSettings:='{}'", "default: true"},
		"trigger-hotkey-by-key-sequence": {"keyModifiers.shift", "Deprecated."},
		"scenes":                         {"- get-scene-list ", "-> {"},
		"CurrentProgramSceneChanged":     {"(event, category: scenes", "Data:", "sceneName", "obs-cli events CurrentProgramSceneChanged"},
		"requests":                       {"general:", "- get-version -> {", "inputs:"},
		"events":                         {"SceneCreated", "InputMuteStateChanged"},
		"ai":                             {"# obs-cli reference for AI agents", "Exit codes:", "obs-cli update", "### scenes", "## Events", "SceneCreated"},
		"update":                         {"--check", "--force", "--to vX.Y.Z", "OBS_CLI_NO_UPDATE_NOTICE"},
		"config":                         {"# url = ", "# update_notice = true"},
	}
	for topic, wants := range cases {
		r := x.ok("help", topic)
		for _, w := range wants {
			if !strings.Contains(r.Out, w) {
				t.Errorf("help %s lacks %q:\n%s", topic, w, r.Out)
			}
		}
	}
	// --help after a name is the same as help <name>.
	if a, b := x.ok("scene", "--help").Out, x.ok("help", "scene").Out; a != b {
		t.Error("scene --help differs")
	}
	if a, b := x.ok("get-scene-list", "-h").Out, x.ok("help", "get-scene-list").Out; a != b {
		t.Error("request -h differs")
	}
	r := x.fail(2, "help", "get-scen-list")
	if !strings.Contains(r.Err, "did you mean: get-scene-list") {
		t.Fatal(r.Err)
	}
	if r := x.fail(2, "help", "zzzzzzzzzzzz"); !strings.Contains(r.Err, `no help for "zzzzzzzzzzzz"`) {
		t.Fatal(r.Err)
	}
}

func TestHelpJSON(t *testing.T) {
	x := newH(t)
	u := decode[map[string]any](t, x.ok("--json").Out)
	for _, k := range []string{"name", "version", "commands", "flags", "env", "exitCodes", "protocol", "requests", "updateCommand"} {
		if _, ok := u[k]; !ok {
			t.Errorf("usage JSON lacks %s", k)
		}
	}
	if len(u["commands"].([]any)) != 11 || u["exitCodes"].(map[string]any)["3"] != "cannot connect to OBS" {
		t.Fatalf("%v", u)
	}
	req := decode[map[string]any](t, x.ok("help", "set-input-mute", "--json").Out)
	if req["requestType"] != "SetInputMute" || req["signature"] == "" || len(req["fields"].([]any)) != 3 {
		t.Fatalf("%v", req)
	}
	ai := decode[map[string]any](t, x.ok("help", "ai", "--json").Out)
	first := ai["requests"].([]any)[0].(map[string]any)
	if _, ok := first["fields"]; !ok {
		t.Fatal("help ai --json must include full request specs")
	}
	for _, topic := range []string{"scene", "requests", "events", "scenes", "SceneCreated"} {
		decode[map[string]any](t, x.ok("help", topic, "--json").Out)
	}
	e := jsonLines(t, x.fail(2, "help", "nope", "--json").Err)
	if e[0]["error"].(map[string]any)["kind"] != "usage" {
		t.Fatal(e)
	}
}
