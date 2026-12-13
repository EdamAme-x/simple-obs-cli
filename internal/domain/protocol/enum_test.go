package protocol

import (
	"encoding/json"
	"os"
	"testing"
)

func TestEnumValue(t *testing.T) {
	p, err := Parse([]byte(`{"requests":[{"requestType":"A"}],"enums":[
	 {"enumType":"EventSubscription","enumIdentifiers":[
	  {"enumIdentifier":"None","enumValue":0},
	  {"enumIdentifier":"General","enumValue":"(1 << 0)"},
	  {"enumIdentifier":"Scenes","enumValue":"(1 << 2)"},
	  {"enumIdentifier":"All","enumValue":"(General | Scenes)"},
	  {"enumIdentifier":"InputVolumeMeters","enumValue":"(1 << 16)"},
	  {"enumIdentifier":"Loop","enumValue":"(Loop | General)"},
	  {"enumIdentifier":"Bad","enumValue":"(1 << x)"},
	  {"enumIdentifier":"Unknown","enumValue":"(General | Nope)"},
	  {"enumIdentifier":"Obj","enumValue":{}}]},
	 {"enumType":"RequestBatchExecutionType","enumIdentifiers":[
	  {"enumIdentifier":"None","enumValue":-1},{"enumIdentifier":"Parallel","enumValue":2},{"enumIdentifier":"Hex","enumValue":"0x10"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		enum, name string
		want       int64
		ok         bool
	}{
		{"EventSubscription", "None", 0, true},
		{"event-subscription", "input-volume-meters", 1 << 16, true},
		{"EventSubscription", "All", 5, true},
		{"RequestBatchExecutionType", "none", -1, true},
		{"request_batch_execution_type", "PARALLEL", 2, true},
		{"RequestBatchExecutionType", "Hex", 16, true},
		{"EventSubscription", "Loop", 0, false},
		{"EventSubscription", "Bad", 0, false},
		{"EventSubscription", "Unknown", 0, false},
		{"EventSubscription", "Obj", 0, false},
		{"EventSubscription", "Missing", 0, false},
		{"NoSuchEnum", "x", 0, false},
	} {
		if got, ok := p.EnumValue(c.enum, c.name); got != c.want || ok != c.ok {
			t.Errorf("%s.%s = %d %v", c.enum, c.name, got, ok)
		}
	}
	if n := p.EnumNames("RequestBatchExecutionType"); len(n) != 3 || n[1] != "Parallel" {
		t.Fatal(n)
	}
	if p.EnumNames("x") != nil {
		t.Fatal("names of a missing enum")
	}
	var nilP *Protocol
	if _, ok := nilP.EnumValue("a", "b"); ok {
		t.Fatal("nil protocol")
	}
	// Enums survive the compiled cache.
	b, _ := Encode(p)
	q, err := Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := q.EnumValue("EventSubscription", "All"); !ok || v != 5 {
		t.Fatal(v, ok)
	}
}

// The real description: every numeric enum value resolves (some enums, such as
// ObsOutputState, have string values).
func TestUpstreamEnums(t *testing.T) {
	path := os.Getenv("OBS_CLI_UPSTREAM_PROTOCOL")
	if path == "" {
		t.Skip("set OBS_CLI_UPSTREAM_PROTOCOL")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range p.Enums {
		for _, v := range e.Identifiers {
			var name string
			if json.Unmarshal(v.Value, &name) == nil && name == v.Name {
				continue // string-valued
			}
			if _, ok := p.EnumValue(e.Type, v.Name); !ok {
				t.Errorf("%s.%s = %s", e.Type, v.Name, string(v.Value))
			}
		}
	}
	// All grows with new categories (5.0.0: 0x3ff, later 0xfff); it always covers General.
	if v, _ := p.EnumValue("EventSubscription", "All"); v&1 == 0 {
		t.Errorf("All = %#x", v)
	}
}

// Arbitrary enum values never panic or loop.
func FuzzEnumValue(f *testing.F) {
	for _, s := range []string{`0`, `-1`, `"(1 << 16)"`, `"(A | B)"`, `"(A | A)"`, `"0x10"`, `"(1 << 99)"`, `{}`} {
		f.Add(s, "A")
	}
	f.Fuzz(func(t *testing.T, value, name string) {
		if !json.Valid([]byte(value)) {
			return
		}
		p := New([]Request{{Type: "R"}}, nil)
		p.Enums = []Enum{{Type: "E", Identifiers: []EnumValue{
			{Name: "A", Value: json.RawMessage(value)},
			{Name: "B", Value: json.RawMessage(`"(A | 2)"`)},
		}}}
		p.EnumValue("E", name)
		p.EnumValue("E", "B")
	})
}
