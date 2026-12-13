package protocol_test

import (
	"os"
	"reflect"
	"testing"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/protocol"
	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
)

func TestParse(t *testing.T) {
	p := obstest.Protocol(t)
	if len(p.Requests) != 13 || len(p.Events) != 3 {
		t.Fatalf("%d requests, %d events", len(p.Requests), len(p.Events))
	}
	for _, bad := range []string{`{`, `{"requests":[]}`, `[]`, `{"requests":"x"}`} {
		if _, err := protocol.Parse([]byte(bad)); err == nil {
			t.Errorf("Parse(%s) accepted", bad)
		}
	}
}

func TestLookup(t *testing.T) {
	p := obstest.Protocol(t)
	for _, name := range []string{"GetSceneList", "get-scene-list", "get_scene_list", "GETSCENELIST", "getscenelist"} {
		if r, ok := p.Request(name); !ok || r.Type != "GetSceneList" {
			t.Errorf("Request(%q) = %v, %v", name, r, ok)
		}
	}
	if _, ok := p.Request("nope"); ok {
		t.Error("found unknown request")
	}
	if e, ok := p.Event("scene-created"); !ok || e.Subscription != "Scenes" {
		t.Errorf("Event = %v %v", e, ok)
	}
	if _, ok := p.Event("nope"); ok {
		t.Error("found unknown event")
	}
	var nilP *protocol.Protocol
	if _, ok := nilP.Request("x"); ok {
		t.Error("nil protocol found a request")
	}
	if _, ok := nilP.Event("x"); ok || nilP.Categories() != nil || nilP.ByCategory("x") != nil || nilP.Suggest("x", 1) != nil {
		t.Error("nil protocol not empty")
	}
}

func TestCategories(t *testing.T) {
	p := obstest.Protocol(t)
	want := []string{"general", "inputs", "record", "scenes", "sources", "stream"}
	if got := p.Categories(); !reflect.DeepEqual(got, want) {
		t.Errorf("Categories = %v", got)
	}
	n := 0
	for _, c := range want {
		n += len(p.ByCategory(c))
	}
	if n != len(p.Requests) {
		t.Errorf("categories cover %d of %d", n, len(p.Requests))
	}
	if got := p.ByCategory("SCENES"); len(got) != 3 || got[0].Type != "GetSceneList" {
		t.Errorf("ByCategory order: %v", got)
	}
}

func TestFields(t *testing.T) {
	p := obstest.Protocol(t)
	r, _ := p.Request("TriggerHotkeyByKeySequence")
	if f, ok := r.Field("keyModifiers.shift"); !ok || f.Type != "Boolean" {
		t.Errorf("exact dotted field: %v", f)
	}
	if f, ok := r.Field("keyModifiers.control"); !ok || f.Name != "keyModifiers" {
		t.Errorf("parent of dotted key: %v", f)
	}
	if _, ok := r.Field("nope"); ok {
		t.Error("unknown field found")
	}
	if _, ok := r.Field("keyModifiersX.y"); ok {
		t.Error("prefix without dot matched")
	}
	var names []string
	for _, f := range r.PositionalFields() {
		names = append(names, f.Name)
	}
	if !reflect.DeepEqual(names, []string{"keyId", "keyModifiers"}) {
		t.Errorf("PositionalFields = %v", names)
	}
	m, _ := p.Request("SetInputMute")
	names = nil
	for _, f := range m.PositionalFields() {
		names = append(names, f.Name)
	}
	if !reflect.DeepEqual(names, []string{"inputName", "inputMuted"}) {
		t.Errorf("PositionalFields = %v", names)
	}
}

func TestNaming(t *testing.T) {
	for in, want := range map[string]string{
		"GetSceneList": "get-scene-list", "GetSceneItemId": "get-scene-item-id", "OpenVideoMixProjector": "open-video-mix-projector",
		"GetHTTPPort": "get-http-port", "Sleep": "sleep", "Get3DTransform": "get3-d-transform", "": "",
	} {
		if got := protocol.Kebab(in); got != want {
			t.Errorf("Kebab(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"get-scene-list": "GetSceneList", "get_scene_list": "GetSceneList", "GetSceneList": "GetSceneList",
		"getVersion": "GetVersion", "x": "X", "": "", "a--b": "AB",
	} {
		if got := protocol.Pascal(in); got != want {
			t.Errorf("Pascal(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSuggest(t *testing.T) {
	p := obstest.Protocol(t)
	if got := p.Suggest("scenelist", 5); !reflect.DeepEqual(got, []string{"get-scene-list"}) {
		t.Errorf("substring: %v", got)
	}
	if got := p.Suggest("get-sene-list", 5); len(got) == 0 || got[0] != "get-scene-list" {
		t.Errorf("typo: %v", got)
	}
	if got := p.Suggest("set-input-mut", 1); !reflect.DeepEqual(got, []string{"set-input-mute"}) {
		t.Errorf("limit: %v", got)
	}
	if got := p.Suggest("zzzzzzzzzzzz", 5); len(got) != 0 {
		t.Errorf("nonsense: %v", got)
	}
}

func TestCoerce(t *testing.T) {
	f := func(typ string) *protocol.Field { return &protocol.Field{Name: "x", Type: typ} }
	ok := []struct {
		f    *protocol.Field
		in   string
		want any
	}{
		{nil, "1", "1"}, {f("String"), "true", "true"}, {f("Number"), "-3", int64(-3)}, {f("Number"), "1.5", 1.5},
		{f("Boolean"), "false", false}, {f("Object"), `{"a":1}`, map[string]any{"a": float64(1)}},
		{f("Object"), "text", "text"}, {f("Array<String>"), `["a"]`, []any{"a"}}, {f("Any"), "null", nil},
		{f("FutureType"), "raw", "raw"},
	}
	for _, c := range ok {
		got, err := protocol.Coerce(c.f, c.in)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("Coerce(%v, %q) = %#v, %v", c.f, c.in, got, err)
		}
	}
	for _, c := range []struct{ typ, in string }{{"Number", "x"}, {"Boolean", "yes"}} {
		if _, err := protocol.Coerce(f(c.typ), c.in); err == nil {
			t.Errorf("Coerce(%s, %q) accepted", c.typ, c.in)
		}
	}
	for in, want := range map[string]string{"String": "str", "Number": "num", "Boolean": "bool", "Object": "obj", "Any": "any",
		"Array<String>": "str[]", "Array<Object>": "obj[]", "Array<Array<Number>>": "num[][]", "Weird": "Weird"} {
		if got := protocol.ShortType(in); got != want {
			t.Errorf("ShortType(%s) = %s", in, got)
		}
	}
}

// TestUpstreamProtocol checks that the live upstream description still parses
// and that every request maps to a unique CLI name. CI runs it daily so
// protocol changes are noticed before users hit them.
func TestUpstreamProtocol(t *testing.T) {
	path := os.Getenv("OBS_CLI_UPSTREAM_PROTOCOL")
	if path == "" {
		t.Skip("set OBS_CLI_UPSTREAM_PROTOCOL to a downloaded protocol.json")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := protocol.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for _, r := range p.Requests {
		k := protocol.Kebab(r.Type)
		if prev, dup := seen[k]; dup {
			t.Errorf("%s and %s both map to %s", prev, r.Type, k)
		}
		seen[k] = r.Type
		if got, ok := p.Request(k); !ok || got.Type != r.Type {
			t.Errorf("%s not reachable as %s", r.Type, k)
		}
		if protocol.Pascal(k) != r.Type && protocol.Normalize(protocol.Pascal(k)) != protocol.Normalize(r.Type) {
			t.Errorf("Pascal(%s) = %s", k, protocol.Pascal(k))
		}
	}
	t.Logf("%d requests, %d events", len(p.Requests), len(p.Events))
}
