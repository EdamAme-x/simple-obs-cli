package main

import (
	"encoding/json"
	"testing"

	"github.com/EdamAme-x/obs-mcp/internal/spec"
)

func TestBuildData(t *testing.T) {
	cases := []struct {
		req  string
		args []string
		want string
	}{
		{"SetInputMute", []string{"Mic", "true"}, `{"inputMuted":true,"inputName":"Mic"}`},
		{"set-input-volume", []string{"inputName=Mic", "inputVolumeDb=-10.5"}, `{"inputName":"Mic","inputVolumeDb":-10.5}`},
		{"SetCurrentProgramScene", []string{"Scene 2"}, `{"sceneName":"Scene 2"}`},
		{"SetInputSettings", []string{"inputName=T", `inputSettings:={"text":"hi"}`}, `{"inputName":"T","inputSettings":{"text":"hi"}}`},
		{"TriggerHotkeyByKeySequence", []string{"keyId=OBS_KEY_A", "keyModifiers.shift=true"}, `{"keyId":"OBS_KEY_A","keyModifiers":{"shift":true}}`},
		{"SetInputMute", []string{`{"inputName":"Mic","inputMuted":false}`}, `{"inputMuted":false,"inputName":"Mic"}`},
	}
	for _, c := range cases {
		d, err := buildData(spec.FindRequest(c.req), c.args)
		if err != nil {
			t.Fatalf("%s: %v", c.req, err)
		}
		b, _ := json.Marshal(d)
		if string(b) != c.want {
			t.Errorf("%s %v = %s, want %s", c.req, c.args, b, c.want)
		}
	}
	if _, err := buildData(spec.FindRequest("SetInputMute"), []string{"inputMutd=true"}); err == nil {
		t.Error("want unknown-argument error")
	}
	if _, err := buildData(spec.FindRequest("SetInputVolume"), []string{"inputVolumeDb=loud"}); err == nil {
		t.Error("want number error")
	}
}

func TestKebab(t *testing.T) {
	for in, want := range map[string]string{"GetSceneList": "get-scene-list", "GetHotkeyList": "get-hotkey-list", "OpenVideoMixProjector": "open-video-mix-projector"} {
		if got := spec.Kebab(in); got != want {
			t.Errorf("%s = %s", in, got)
		}
	}
}
