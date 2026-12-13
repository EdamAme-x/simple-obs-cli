package usecase_test

import (
	"testing"

	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

func TestResolveRequest(t *testing.T) {
	p := obstest.Protocol(t)
	avail := []string{"GetVersion", "VendorMagicThing"}
	cases := []struct {
		name, want  string
		spec, known bool
	}{
		{"get-scene-list", "GetSceneList", true, true},
		{"GetSceneList", "GetSceneList", true, true},
		{"set_input_mute", "SetInputMute", true, true},
		{"vendor-magic-thing", "VendorMagicThing", false, true},
		{"brand-new-request", "BrandNewRequest", false, false},
	}
	for _, c := range cases {
		r := usecase.ResolveRequest(p, avail, c.name)
		if r.Type != c.want || (r.Spec != nil) != c.spec {
			t.Errorf("%s: %+v", c.name, r)
		}
		if usecase.IsKnown(p, avail, c.name) != c.known {
			t.Errorf("%s: known", c.name)
		}
	}
	// No protocol at all: pure pass-through.
	if r := usecase.ResolveRequest(nil, nil, "get-scene-list"); r.Type != "GetSceneList" || r.Spec != nil {
		t.Fatalf("%+v", r)
	}
	if usecase.IsKnown(nil, nil, "x") {
		t.Fatal("known without data")
	}
}
