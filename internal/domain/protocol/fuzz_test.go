package protocol_test

import (
	"strings"
	"testing"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/protocol"
	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
)

func ascii(s string) bool {
	return strings.IndexFunc(s, func(c rune) bool {
		return !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_", c)
	}) < 0
}

// Every spelling of a name normalizes to the same key.
func FuzzNaming(f *testing.F) {
	for _, s := range []string{"GetSceneList", "get-scene-list", "get_http_port", "GetHTTPPort", "x", "", "a--b", "Get3DTransform"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		k, p := protocol.Kebab(s), protocol.Pascal(s)
		if !ascii(s) {
			return
		}
		if n := protocol.Normalize(s); protocol.Normalize(k) != n || protocol.Normalize(p) != n {
			t.Fatalf("%q: kebab %q pascal %q", s, k, p)
		}
		if protocol.Kebab(k) != k {
			t.Fatalf("Kebab not idempotent: %q -> %q", k, protocol.Kebab(k))
		}
	})
}

// Parse never panics, and whatever it accepts is fully reachable.
func FuzzParse(f *testing.F) {
	f.Add(obstest.ProtocolJSON)
	f.Add([]byte(`{"requests":[{"requestType":"A","category":"c","requestFields":[{"valueName":"x","valueType":"Number"}]}]}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`null`))
	f.Fuzz(func(t *testing.T, b []byte) {
		p, err := protocol.Parse(b)
		if err != nil {
			return
		}
		for _, r := range p.Requests {
			if _, ok := p.Request(r.Type); !ok {
				t.Fatalf("%s unreachable", r.Type)
			}
			for _, f := range r.Fields {
				if _, ok := r.Field(f.Name); !ok {
					t.Fatalf("%s.%s unreachable", r.Type, f.Name)
				}
			}
			_ = r.PositionalFields()
		}
		_ = p.Categories()
		_ = p.Suggest("x", 3)
	})
}

// Coerce never panics and returns a value of the declared kind.
func FuzzCoerce(f *testing.F) {
	for _, s := range []string{"1", "-1.5", "true", "{}", "[1]", "x", "", "1e400", "NaN"} {
		f.Add("Number", s)
		f.Add("Boolean", s)
		f.Add("Object", s)
	}
	f.Fuzz(func(t *testing.T, typ, v string) {
		x, err := protocol.Coerce(&protocol.Field{Name: "f", Type: typ}, v)
		if err != nil {
			return
		}
		switch typ {
		case "Number":
			switch x.(type) {
			case int64, float64:
			default:
				t.Fatalf("Number %q -> %T", v, x)
			}
		case "Boolean":
			if _, ok := x.(bool); !ok {
				t.Fatalf("Boolean %q -> %T", v, x)
			}
		}
	})
}

func TestShortTypeTable(t *testing.T) {
	for in, want := range map[string]string{
		"String": "str", "Number": "num", "Boolean": "bool", "Object": "obj", "Any": "any",
		"Array<String>": "str[]", "Array<Array<Number>>": "num[][]",
	} {
		if got := protocol.ShortType(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
	if protocol.ShortType("Weird") == "" {
		t.Error("unknown type rendered empty")
	}
}

func TestNilProtocolIsSafe(t *testing.T) {
	var p *protocol.Protocol
	if _, ok := p.Request("x"); ok {
		t.Fatal("request")
	}
	if _, ok := p.Event("x"); ok {
		t.Fatal("event")
	}
	if p.Categories() != nil || p.ByCategory("x") != nil || p.Suggest("x", 1) != nil {
		t.Fatal("non-nil results")
	}
}

// The fast path must agree with the obvious definition for every input.
func FuzzNormalizeMatchesReference(f *testing.F) {
	for _, s := range []string{"GetSceneList", "get-scene_list", "ÄÖ-ü", "İ", "", "A\x80b"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		want := strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(s))
		if got := protocol.Normalize(s); got != want {
			t.Fatalf("Normalize(%q) = %q, want %q", s, got, want)
		}
	})
}
