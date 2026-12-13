package usecase_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/protocol"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

// settingsProtocol mirrors the upstream shapes of the overlay setters and their getters.
func settingsProtocol() *protocol.Protocol {
	obj := func(n string) protocol.Field { return protocol.Field{Name: n, Type: "Object"} }
	str := func(n string) protocol.Field { return protocol.Field{Name: n, Type: "String"} }
	return protocol.New([]protocol.Request{
		{Type: "GetInputSettings", Fields: []protocol.Field{str("inputName"), str("inputUuid")}, Response: []protocol.Field{obj("inputSettings"), str("inputKind")}},
		{Type: "SetInputSettings", Fields: []protocol.Field{str("inputName"), str("inputUuid"), obj("inputSettings"), {Name: "overlay", Type: "Boolean"}}},
		{Type: "GetSourceFilter", Fields: []protocol.Field{str("sourceName"), str("filterName")}, Response: []protocol.Field{obj("filterSettings")}},
		{Type: "GetOtherFilterThing", Fields: []protocol.Field{str("notInSetter")}, Response: []protocol.Field{obj("filterSettings")}},
		{Type: "SetSourceFilterSettings", Fields: []protocol.Field{str("sourceName"), str("filterName"), obj("filterSettings"), {Name: "overlay", Type: "Boolean"}}},
		{Type: "SetOutputSettings", Fields: []protocol.Field{str("outputName"), obj("outputSettings")}}, // no overlay
		{Type: "GetOutputSettings", Fields: []protocol.Field{str("outputName")}, Response: []protocol.Field{obj("outputSettings")}},
		{Type: "SetNoGetter", Fields: []protocol.Field{obj("x"), {Name: "overlay", Type: "Boolean"}}},
	}, nil)
}

type scriptedOBS struct {
	fakeOBS
	reply string
	err   error
	got   []map[string]any
}

func (s *scriptedOBS) Call(_ context.Context, t string, d map[string]any) (json.RawMessage, error) {
	s.calls = append(s.calls, t)
	s.got = append(s.got, d)
	return json.RawMessage(s.reply), s.err
}

func TestMergeNestedSettings(t *testing.T) {
	p := settingsProtocol()
	set, _ := p.Request("SetInputSettings")
	o := &scriptedOBS{reply: `{"inputKind":"text","inputSettings":{"text":"Hi","font":{"face":"Sans","size":48,"style":"Bold"}}}`}
	data := map[string]any{"inputName": "Title", "inputSettings": map[string]any{"font": map[string]any{"size": 96}, "color": 1}}
	usecase.MergeNestedSettings(context.Background(), o, p, set, data)
	want := map[string]any{"text": "Hi", "color": 1, "font": map[string]any{"face": "Sans", "size": 96, "style": "Bold"}}
	if !reflect.DeepEqual(data["inputSettings"], want) {
		t.Fatalf("%v", data["inputSettings"])
	}
	if o.calls[0] != "GetInputSettings" || !reflect.DeepEqual(o.got[0], map[string]any{"inputName": "Title"}) {
		t.Fatalf("%v %v", o.calls, o.got)
	}

	// The filter getter is the one whose arguments the setter has.
	fset, _ := p.Request("SetSourceFilterSettings")
	o = &scriptedOBS{reply: `{"filterSettings":{"n":{"a":1,"b":2}}}`}
	data = map[string]any{"sourceName": "S", "filterName": "F", "filterSettings": map[string]any{"n": map[string]any{"b": 3}}}
	usecase.MergeNestedSettings(context.Background(), o, p, fset, data)
	if o.calls[0] != "GetSourceFilter" || !reflect.DeepEqual(data["filterSettings"], map[string]any{"n": map[string]any{"a": 1.0, "b": 3}}) {
		t.Fatalf("%v %v", o.calls, data)
	}
}

func TestMergeNestedSettingsSkips(t *testing.T) {
	p := settingsProtocol()
	req := func(n string) *protocol.Request { r, _ := p.Request(n); return r }
	nested := func() map[string]any { return map[string]any{"font": map[string]any{"size": 1}} }
	for name, c := range map[string]struct {
		spec *protocol.Request
		data map[string]any
		obs  *scriptedOBS
	}{
		"flat values (OBS overlays them)": {req("SetInputSettings"), map[string]any{"inputSettings": map[string]any{"a": 1}}, &scriptedOBS{}},
		"overlay=false replaces":          {req("SetInputSettings"), map[string]any{"inputSettings": nested(), "overlay": false}, &scriptedOBS{}},
		"no overlay field":                {req("SetOutputSettings"), map[string]any{"outputSettings": nested()}, &scriptedOBS{}},
		"no getter":                       {req("SetNoGetter"), map[string]any{"x": nested()}, &scriptedOBS{}},
		"no description":                  {nil, map[string]any{"inputSettings": nested()}, &scriptedOBS{}},
		"getter fails":                    {req("SetInputSettings"), map[string]any{"inputSettings": nested()}, &scriptedOBS{err: errors.New("x")}},
		"getter reply unusable":           {req("SetInputSettings"), map[string]any{"inputSettings": nested()}, &scriptedOBS{reply: `{"inputSettings":null}`}},
	} {
		before, _ := json.Marshal(c.data)
		usecase.MergeNestedSettings(context.Background(), c.obs, p, c.spec, c.data)
		if after, _ := json.Marshal(c.data); string(after) != string(before) {
			t.Errorf("%s: changed to %s", name, after)
		}
	}
	usecase.MergeNestedSettings(context.Background(), &scriptedOBS{}, nil, req("SetInputSettings"), map[string]any{"inputSettings": nested()})
	usecase.MergeNestedSettings(context.Background(), &scriptedOBS{}, p, req("SetInputSettings"), nil)
}
