package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/EdamAme-x/simple-obs-cli/internal/spec"
)

func TestBuildData(t *testing.T) {
	cases := []struct {
		req   string
		args  []string
		stdin string
		want  string
	}{
		{"SetInputMute", []string{"Mic", "true"}, "", `{"inputMuted":true,"inputName":"Mic"}`},
		{"set-input-volume", []string{"inputName=Mic", "inputVolumeDb=-10.5"}, "", `{"inputName":"Mic","inputVolumeDb":-10.5}`},
		{"set-input-volume", []string{"inputName=Mic", "inputVolumeMul=1"}, "", `{"inputName":"Mic","inputVolumeMul":1}`},
		{"SetCurrentProgramScene", []string{"Scene 2"}, "", `{"sceneName":"Scene 2"}`},
		{"SetCurrentProgramScene", []string{"sceneName=a=b"}, "", `{"sceneName":"a=b"}`},
		{"SetInputSettings", []string{"inputName=T", `inputSettings:={"text":"hi"}`}, "", `{"inputName":"T","inputSettings":{"text":"hi"}}`},
		{"SetInputSettings", []string{"inputName=T", `inputSettings={"n":1}`}, "", `{"inputName":"T","inputSettings":{"n":1}}`},
		{"SetInputSettings", []string{"inputName=T", `inputSettings=notjson`}, "", `{"inputName":"T","inputSettings":"notjson"}`},
		{"TriggerHotkeyByKeySequence", []string{"keyId=OBS_KEY_A", "keyModifiers.shift=true"}, "", `{"keyId":"OBS_KEY_A","keyModifiers":{"shift":true}}`},
		{"SetInputMute", []string{`{"inputName":"Mic","inputMuted":false}`}, "", `{"inputMuted":false,"inputName":"Mic"}`},
		{"SetInputMute", []string{"-"}, `{"inputName":"Mic","inputMuted":true}`, `{"inputMuted":true,"inputName":"Mic"}`},
		{"SetInputMute", []string{"-", "inputMuted=false"}, `{"inputName":"Mic","inputMuted":true}`, `{"inputMuted":false,"inputName":"Mic"}`},
		{"SetInputMute", []string{"inputMuted=true", "Mic"}, "", `{"inputMuted":true,"inputName":"Mic"}`},
		{"GetSceneList", nil, "", `{}`},
	}
	for _, c := range cases {
		d, err := buildData(spec.FindRequest(c.req), c.args, strings.NewReader(c.stdin))
		if err != nil {
			t.Fatalf("%s %v: %v", c.req, c.args, err)
		}
		b, _ := json.Marshal(d)
		if string(b) != c.want {
			t.Errorf("%s %v = %s, want %s", c.req, c.args, b, c.want)
		}
	}
}

func TestBuildDataRaw(t *testing.T) {
	// Unknown (vendor) requests: key=value stays a string, key:= is JSON.
	d, err := buildData(nil, []string{"a=1", "b:=2", `c:="x"`}, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(d)
	if string(b) != `{"a":"1","b":2,"c":"x"}` {
		t.Errorf("got %s", b)
	}
}

func TestBuildDataErrors(t *testing.T) {
	cases := []struct {
		req   string
		args  []string
		stdin string
		want  string
	}{
		{"SetInputMute", []string{"inputMutd=true"}, "", `unknown argument "inputMutd"`},
		{"SetInputVolume", []string{"inputVolumeDb=loud"}, "", "expected a number"},
		{"SetInputMute", []string{"inputMuted=yes"}, "", "expected true/false"},
		{"SetInputMute", []string{"Mic", "maybe"}, "", "expected true/false"},
		{"SetInputMute", []string{"Mic", "true", "extra"}, "", "too many arguments"},
		{"SetInputMute", []string{"{broken"}, "", "invalid JSON object"},
		{"SetInputMute", []string{"-"}, "[1]", "invalid JSON object"},
		{"SetInputSettings", []string{"inputSettings:={"}, "", "invalid JSON"},
		{"", []string{"positional"}, "", "needs key=value"},
	}
	for _, c := range cases {
		var r *spec.Request
		if c.req != "" {
			r = spec.FindRequest(c.req)
		}
		_, err := buildData(r, c.args, strings.NewReader(c.stdin))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s %v: got %v, want %q", c.req, c.args, err, c.want)
		}
	}
}

func TestParseGlobals(t *testing.T) {
	g, rest, err := parseGlobals([]string{"--url", "ws://x", "get-version", "--password=p", "--compact", "-o", "f", "--timeout", "1s", "--config=c.toml", "--", "--url", "y"})
	if err != nil {
		t.Fatal(err)
	}
	want := globals{config: "c.toml", url: "ws://x", password: "p", timeout: "1s", out: "f", compact: true}
	if g != want {
		t.Errorf("globals %+v", g)
	}
	if strings.Join(rest, " ") != "get-version --url y" {
		t.Errorf("rest %v", rest)
	}
	if _, _, err := parseGlobals([]string{"--url"}); err == nil {
		t.Error("missing value accepted")
	}
}

func FuzzBuildData(f *testing.F) {
	for _, s := range []string{"Mic", "inputMuted=true", "a:={}", "{}", "x.y.z=1", "=", ":=", "k:=[1,{\"a\":null}]"} {
		f.Add("SetInputMute", s)
	}
	f.Fuzz(func(t *testing.T, req, arg string) {
		r := spec.FindRequest(req)
		d, err := buildData(r, []string{arg}, strings.NewReader(""))
		if err != nil {
			return
		}
		if _, err := json.Marshal(d); err != nil {
			t.Fatalf("unmarshalable data for %q: %v", arg, err)
		}
	})
}
