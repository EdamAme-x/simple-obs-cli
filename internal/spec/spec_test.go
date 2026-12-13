package spec

import (
	"sort"
	"strings"
	"testing"
)

func TestEmbeddedProtocol(t *testing.T) {
	if len(Requests) < 140 || len(Events) < 50 {
		t.Fatalf("protocol looks truncated: %d requests, %d events", len(Requests), len(Events))
	}
}

func TestKebab(t *testing.T) {
	for in, want := range map[string]string{
		"GetSceneList": "get-scene-list", "GetHotkeyList": "get-hotkey-list",
		"OpenVideoMixProjector": "open-video-mix-projector", "GetSceneItemId": "get-scene-item-id",
		"TriggerHotkeyByKeySequence": "trigger-hotkey-by-key-sequence", "Sleep": "sleep",
	} {
		if got := Kebab(in); got != want {
			t.Errorf("Kebab(%s) = %s, want %s", in, got, want)
		}
	}
}

// Every request must be reachable by every spelling, without collisions.
func TestFindRequestAllSpellings(t *testing.T) {
	seen := map[string]string{}
	for _, r := range Requests {
		k := Kebab(r.Type)
		if prev, dup := seen[k]; dup {
			t.Errorf("%s and %s share %s", prev, r.Type, k)
		}
		seen[k] = r.Type
		for _, name := range []string{r.Type, k, strings.ToLower(r.Type), strings.ReplaceAll(k, "-", "_"), strings.ToUpper(k)} {
			if got := FindRequest(name); got == nil || got.Type != r.Type {
				t.Errorf("FindRequest(%q) = %v", name, got)
			}
		}
	}
	if FindRequest("NoSuchRequest") != nil {
		t.Error("found a request that does not exist")
	}
}

func TestFindEvent(t *testing.T) {
	for _, e := range Events {
		if got := FindEvent(Kebab(e.Type)); got == nil || got.Type != e.Type {
			t.Errorf("FindEvent(%s)", e.Type)
		}
		if !strings.Contains(e.Detail(), e.Type) {
			t.Errorf("Detail(%s)", e.Type)
		}
	}
}

func TestCategories(t *testing.T) {
	cats := Categories()
	if !sort.StringsAreSorted(cats) || len(cats) < 10 {
		t.Fatalf("categories %v", cats)
	}
	n := 0
	for _, c := range cats {
		n += len(ByCategory(c))
	}
	if n != len(Requests) {
		t.Errorf("categories cover %d of %d requests", n, len(Requests))
	}
}

func TestDetailAndSignature(t *testing.T) {
	for _, r := range Requests {
		d := r.Detail()
		if !strings.Contains(d, Kebab(r.Type)) || !strings.Contains(d, "Example:") {
			t.Errorf("Detail(%s) incomplete", r.Type)
		}
		for _, f := range r.Fields {
			if !strings.Contains(d, f.Name) || !strings.Contains(r.Signature(), f.Name) {
				t.Errorf("%s: field %s missing from help", r.Type, f.Name)
			}
		}
	}
	r := FindRequest("SetInputMute")
	if got, want := r.Signature(), "set-input-mute inputName?:str inputUuid?:str inputMuted:bool -> {}"; got != want {
		t.Errorf("Signature = %q, want %q", got, want)
	}
	if !strings.Contains(r.Detail(), "obs-cli set-input-mute inputName=... inputMuted=true") {
		t.Errorf("example missing name/uuid pair:\n%s", r.Detail())
	}
	if got := FindRequest("GetSceneList").Signature(); !strings.Contains(got, "scenes:obj[]") {
		t.Errorf("Signature = %q", got)
	}
}

func TestReference(t *testing.T) {
	ref := Reference()
	for _, r := range Requests {
		if !strings.Contains(ref, "- "+Kebab(r.Type)+" ") {
			t.Errorf("reference misses %s", r.Type)
		}
	}
	for _, e := range Events {
		if !strings.Contains(ref, e.Type) {
			t.Errorf("reference misses event %s", e.Type)
		}
	}
}

func TestSuggest(t *testing.T) {
	s := Suggest("scenelist")
	if len(s) == 0 || s[0] != "get-scene-list" {
		t.Errorf("Suggest = %v", s)
	}
	if len(Suggest("zzzz")) != 0 {
		t.Error("unexpected suggestions")
	}
}

func TestShortTypes(t *testing.T) {
	for in, want := range map[string]string{"String": "str", "Number": "num", "Boolean": "bool", "Object": "obj", "Array<String>": "str[]", "Array<Object>": "obj[]", "Any": "any"} {
		if got := short(in); got != want {
			t.Errorf("short(%s) = %s", in, got)
		}
	}
}

func TestExample(t *testing.T) {
	for typ, want := range map[string]string{"Number": "x=0", "Boolean": "x=true", "Object": "x:='{}'", "Any": "x:='{}'", "Array<String>": "x:='[]'", "String": "x=..."} {
		if got := example(Field{Name: "x", Type: typ}); got != want {
			t.Errorf("example(%s) = %s", typ, got)
		}
	}
}
