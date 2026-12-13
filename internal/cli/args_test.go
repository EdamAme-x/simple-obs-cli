package cli

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/protocol"
	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
)

func spec(t *testing.T, name string) *protocol.Request {
	r, ok := obstest.Protocol(t).Request(name)
	if !ok {
		t.Fatal(name)
	}
	return r
}

func TestBuildData(t *testing.T) {
	mute := spec(t, "SetInputMute")
	cases := []struct {
		spec *protocol.Request
		args []string
		in   string
		want map[string]any
	}{
		{mute, []string{"Mic", "true"}, "", map[string]any{"inputName": "Mic", "inputMuted": true}},
		{mute, []string{"inputMuted=false", "Mic"}, "", map[string]any{"inputName": "Mic", "inputMuted": false}},
		{mute, []string{"-"}, `{"inputName":"x"}`, map[string]any{"inputName": "x"}},
		{mute, []string{`{"a":1}`, `b:=[1]`}, "", map[string]any{"a": float64(1), "b": []any{float64(1)}}},
		{nil, []string{"a=1", "b=true", "c=1.5", "d=x", "e=0x1", "f=NaN", "g.h=1", "i="}, "", map[string]any{
			"a": int64(1), "b": true, "c": 1.5, "d": "x", "e": "0x1", "f": "NaN", "g": map[string]any{"h": int64(1)}, "i": ""}},
		{nil, nil, "", map[string]any{}},
		{nil, []string{"a.b=1", "a.c=2"}, "", map[string]any{"a": map[string]any{"b": int64(1), "c": int64(2)}}},
		{nil, []string{"a=1", "a.b=2"}, "", map[string]any{"a": map[string]any{"b": int64(2)}}},
		{nil, []string{"url=http://x/?a=b"}, "", map[string]any{"url": "http://x/?a=b"}},
		// --key value flags, in any spelling of the field name.
		{mute, []string{"--input-name", "Mic", "--input-muted"}, "", map[string]any{"inputName": "Mic", "inputMuted": true}},
		{mute, []string{"--inputName=Mic", "--input_muted", "false"}, "", map[string]any{"inputName": "Mic", "inputMuted": false}},
		{mute, []string{"--input-muted", "Mic"}, "", map[string]any{"inputName": "Mic", "inputMuted": true}},
		{mute, []string{"--input-name", "--x"}, "", map[string]any{"inputName": "--x"}},
		{mute, []string{"--", "--input-muted", "true"}, "", map[string]any{"inputName": "--input-muted", "inputMuted": true}},
		{nil, []string{"--scene-name", "A", "--x=1"}, "", map[string]any{"sceneName": "A", "x": int64(1)}},
	}
	for _, c := range cases {
		got, err := BuildData(c.spec, c.args, strings.NewReader(c.in))
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v: %#v %v", c.args, got, err)
		}
	}
}

type badReader struct{}

func (badReader) Read([]byte) (int, error) { return 0, errors.New("io") }

func TestBuildDataFlagErrors(t *testing.T) {
	mute := spec(t, "SetInputMute")
	for _, args := range [][]string{{"--scene-name", "A"}, {"--input-name"}, {"--input-muted=maybe"}} {
		if _, err := BuildData(mute, args, nil); err == nil {
			t.Errorf("%q: no error", args)
		}
	}
	if _, err := BuildData(nil, []string{"--a b"}, nil); err == nil {
		t.Error("invalid key accepted")
	}
	if _, err := BuildData(mute, []string{"--scene-name", "A"}, nil); err == nil || !strings.Contains(err.Error(), "help set-input-mute") {
		t.Errorf("unhelpful error: %v", err)
	}
}

func TestWithLiteral(t *testing.T) {
	for _, c := range []struct {
		args    []string
		literal int
		want    []string
	}{
		{[]string{"a", "b"}, -1, []string{"a", "b"}},
		{[]string{"a", "b"}, 1, []string{"a", "--", "b"}},
		{[]string{"a"}, 3, []string{"--", "a"}},
		{nil, 0, []string{"--"}},
	} {
		if got := withLiteral(c.args, c.literal); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v %d: %v", c.args, c.literal, got)
		}
	}
}

func TestBuildDataErrors(t *testing.T) {
	mute := spec(t, "SetInputMute")
	for _, c := range []struct {
		spec *protocol.Request
		args []string
	}{
		{mute, []string{"nope=1"}},
		{mute, []string{"inputMuted=x"}},
		{mute, []string{"a", "true", "c"}},
		{mute, []string{"x:={"}},
		{mute, []string{"{"}},
		{mute, []string{"Mic", "x"}},
		{nil, []string{"positional"}},
		{nil, []string{"-"}},
	} {
		in := strings.NewReader("[1]")
		if _, err := BuildData(c.spec, c.args, in); err == nil {
			t.Errorf("%v accepted", c.args)
		}
	}
	if _, err := BuildData(nil, []string{"-"}, nil); err == nil {
		t.Fatal("nil stdin accepted")
	}
	if _, err := BuildData(nil, []string{"-"}, badReader{}); err == nil {
		t.Fatal("read error lost")
	}
}

func FuzzBuildData(f *testing.F) {
	for _, s := range []string{"a=1", "x:={\"a\":1}", "{}", "a.b.c=true", "-", "Mic", "=", ":=", "a..b=1", ".a=1"} {
		f.Add(s, "inputMuted=true")
	}
	p, err := protocol.Parse(obstest.ProtocolJSON)
	if err != nil {
		f.Fatal(err)
	}
	mute, _ := p.Request("SetInputMute")
	f.Fuzz(func(t *testing.T, a, b string) {
		for _, s := range []*protocol.Request{nil, mute} {
			_, _ = BuildData(s, []string{a, b}, strings.NewReader(a))
		}
	})
}

// Any input either becomes a message with a numeric op or an error.
func FuzzRawMessage(f *testing.F) {
	for _, s := range [][2]string{{`{"op":6,"d":{}}`, ""}, {"8", `{"requests":[]}`}, {"x", "{"}, {`{"d":1}`, ""}} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		args := []string{a}
		if b != "" {
			args = append(args, b)
		}
		m, err := rawMessage(args, nil)
		if err != nil {
			return
		}
		var v struct {
			Op *int `json:"op"`
		}
		if json.Unmarshal(m, &v) != nil || v.Op == nil {
			t.Fatalf("%q -> %s", args, m)
		}
	})
}

func TestNestedFlags(t *testing.T) {
	set := &protocol.Request{Type: "SetInputSettings", Fields: []protocol.Field{
		{Name: "inputName", Type: "String"}, {Name: "inputSettings", Type: "Object"}, {Name: "overlay", Type: "Boolean"}}}
	got, err := BuildData(set, []string{"--input-name", "T", "--input-settings.font.size", "96", "--input-settings.text=Hi", "--input-settings.on", "true"}, nil)
	if b, _ := json.Marshal(got); err != nil || string(b) != `{"inputName":"T","inputSettings":{"font":{"size":96},"on":true,"text":"Hi"}}` {
		t.Fatalf("%s %v", b, err)
	}
	if _, err := BuildData(set, []string{"--nope.x", "1"}, nil); err == nil || !strings.Contains(err.Error(), "--nope for") {
		t.Fatal(err)
	}
	if got, _ := BuildData(nil, []string{"--input-settings.a", "1"}, nil); !reflect.DeepEqual(got, map[string]any{"inputSettings": map[string]any{"a": int64(1)}}) {
		t.Fatalf("%v", got)
	}
}
