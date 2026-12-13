package cli_test

import (
	"strings"
	"testing"
)

func TestJSONOnlyMode(t *testing.T) {
	x := newH(t)
	for _, enable := range []func(){
		func() {},
		func() { x.Env["OBS_CLI_JSON"] = "1" },
	} {
		enable()
		args := []string{"--json"}
		if x.Env["OBS_CLI_JSON"] != "" {
			args = nil
		}
		for _, cmd := range [][]string{{}, {"help", "scene"}, {"version"}, {"status"}, {"scene"}, {"scene", "Scene"}, {"get-version"}, {"set-input-mute", "Mic", "true"}, {"config"}, {"config", "path"}} {
			r := x.ok(append(cmd, args...)...)
			decode[any](t, r.Out)
			if strings.Count(strings.TrimSpace(r.Out), "\n") != 0 {
				t.Errorf("%v: JSON output spans lines", cmd)
			}
			if r.Err != "" {
				jsonLines(t, r.Err)
			}
		}
	}
}

func TestExitCodesAndErrorKinds(t *testing.T) {
	x := newH(t)
	cases := []struct {
		code int
		kind string
		args []string
	}{
		{2, "usage", []string{"--url"}},
		{2, "usage", []string{"--compact=1"}},
		{2, "usage", []string{"get-scen-list"}},
		{4, "rejected", []string{"scene", "nope"}},
		{2, "usage", []string{"status", "--timeout", "0s"}},
		{2, "usage", []string{"status", "--url", "http://x:1"}},
	}
	for _, c := range cases {
		r := x.fail(c.code, append([]string{"--json"}, c.args...)...)
		e := jsonLines(t, r.Err)[0]["error"].(map[string]any)
		if e["kind"] != c.kind || e["exitCode"] != float64(c.code) || e["message"] == "" {
			t.Errorf("%v: %v", c.args, e)
		}
	}
	x.Env["OBS_URL"] = "ws://127.0.0.1:1"
	r := x.fail(3, "status", "--json")
	e := jsonLines(t, r.Err)[0]["error"].(map[string]any)
	if e["kind"] != "connect" || !strings.Contains(e["hint"].(string), "is OBS running") || strings.Contains(e["message"].(string), "hint") {
		t.Fatal(e)
	}
	r = x.fail(3, "status")
	if !strings.HasPrefix(r.Err, "error: connect ws://127.0.0.1:1") || !strings.Contains(r.Err, "\nhint: ") {
		t.Fatal(r.Err)
	}
}

func TestFlagsAnywhere(t *testing.T) {
	x := newH(t)
	delete(x.Env, "OBS_URL")
	x.Env["OBS_URL"] = "ws://127.0.0.1:1"
	// The flag beats the environment, before or after the command.
	x.ok("--url", x.OBS.URL, "get-version")
	x.ok("get-version", "--url="+x.OBS.URL)
	// "--" ends flag parsing: --json becomes an argument.
	x.Env["OBS_URL"] = x.OBS.URL
	if r := x.ok("set-input-mute", "--", "--json", "true"); r.Out != "" || lastRequest(x).Data["inputName"] != "--json" {
		t.Fatal(r.Out, lastRequest(x).Data)
	}
}

func TestPasswordSources(t *testing.T) {
	x := newH(t)
	s := newPwServer(t)
	x.Env["OBS_URL"] = s
	x.fail(3, "get-version")
	x.ok("get-version", "--password", "pw")
	x.Env["OBS_PASSWORD"] = "pw"
	x.ok("get-version")
	x.fail(3, "get-version", "--password", "wrong")
}

func TestJSONIsNotHTMLEscaped(t *testing.T) {
	x := newH(t)
	x.Env["OBS_URL"] = "ws://127.0.0.1:1"
	if r := x.fail(3, "status", "--json"); strings.Contains(r.Err, `\u003e`) || !strings.Contains(r.Err, "Tools > WebSocket") {
		t.Fatal(r.Err)
	}
}
