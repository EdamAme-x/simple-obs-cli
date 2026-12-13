package cli

import (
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
