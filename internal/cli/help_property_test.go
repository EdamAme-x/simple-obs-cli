package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/protocol"
	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
)

// protocols returns the fixture, plus the upstream description when
// OBS_CLI_UPSTREAM_PROTOCOL points at one (the upstream workflow sets it).
func protocols(t *testing.T) map[string]*protocol.Protocol {
	out := map[string]*protocol.Protocol{"fixture": obstest.Protocol(t)}
	if p := os.Getenv("OBS_CLI_UPSTREAM_PROTOCOL"); p != "" {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		up, err := protocol.Parse(b)
		if err != nil {
			t.Fatal(err)
		}
		out["upstream"] = up
	}
	return out
}

// Every example printed by help must be accepted by the argument parser.
func TestEveryExampleParses(t *testing.T) {
	for src, p := range protocols(t) {
		for i := range p.Requests {
			r := &p.Requests[i]
			ex := example(r)
			args := strings.Fields(strings.TrimPrefix(ex, "obs-cli "+protocol.Kebab(r.Type)))
			for j, a := range args {
				args[j] = strings.ReplaceAll(a, "'", "")
			}
			if _, err := BuildData(r, args, nil); err != nil {
				t.Errorf("%s %s: example %q rejected: %v", src, r.Type, ex, err)
			}
		}
	}
}

// Help for every request and event names every field and renders a signature.
func TestEveryRequestHelp(t *testing.T) {
	for src, p := range protocols(t) {
		for i := range p.Requests {
			r := &p.Requests[i]
			d, sig := requestDetail(r), signature(r)
			if !strings.HasPrefix(sig, protocol.Kebab(r.Type)) || !strings.Contains(d, r.Type) {
				t.Errorf("%s %s: %q", src, r.Type, sig)
			}
			for _, f := range append(append([]protocol.Field{}, r.Fields...), r.Response...) {
				if !strings.Contains(d, f.Name) || !strings.Contains(sig, f.Name+":") && !strings.Contains(sig, f.Name+"?:") {
					t.Errorf("%s %s: field %s missing", src, r.Type, f.Name)
				}
			}
			if j := requestJSON(r); j["requestType"] != r.Type || j["example"] == "" {
				t.Errorf("%s %s: %v", src, r.Type, j)
			}
		}
		for i := range p.Events {
			ev := &p.Events[i]
			d := eventDetail(ev)
			for _, f := range ev.Fields {
				if !strings.Contains(d, f.Name) {
					t.Errorf("%s %s: field %s missing", src, ev.Type, f.Name)
				}
			}
		}
		// Every request appears in the overview, and lines stay within the width.
		list := requestList(p, 100)
		for _, r := range p.Requests {
			if !strings.Contains(list, " "+protocol.Kebab(r.Type)) {
				t.Errorf("%s: %s missing from overview", src, r.Type)
			}
		}
		for _, l := range strings.Split(list, "\n") {
			if len(l) > 100 && strings.Count(strings.TrimSpace(l), " ") > 0 {
				t.Errorf("%s: overview line too long: %q", src, l)
			}
		}
	}
}

// Kebab names are unique, so every request is reachable by its CLI name.
func TestKebabNamesAreUnique(t *testing.T) {
	for src, p := range protocols(t) {
		seen := map[string]string{}
		for _, r := range p.Requests {
			k := protocol.Kebab(r.Type)
			if prev, dup := seen[k]; dup {
				t.Errorf("%s: %s and %s both map to %s", src, prev, r.Type, k)
			}
			seen[k] = r.Type
			if got, ok := p.Request(k); !ok || got.Type != r.Type {
				t.Errorf("%s: %s not reachable as %s", src, r.Type, k)
			}
			if lookupCommand(k) != nil {
				t.Errorf("%s: request %s is shadowed by a built-in command", src, k)
			}
		}
	}
}

func TestExampleArg(t *testing.T) {
	for typ, want := range map[string]string{
		"Number": "x=0", "Boolean": "x=true", "Object": "x:='{}'", "Any": "x:='{}'",
		"Array<String>": "x:='[]'", "String": "x=...", "Future": "x=...",
	} {
		if got := exampleArg(protocol.Field{Name: "x", Type: typ}); got != want {
			t.Errorf("%s: %s", typ, got)
		}
	}
}

func TestQuote(t *testing.T) {
	for _, c := range []struct{ goos, in, want string }{
		{"linux", "/tmp/a/config.toml", "/tmp/a/config.toml"},
		{"linux", "/tmp/a b/c", "'/tmp/a b/c'"},
		{"darwin", "/tmp/it's", `'/tmp/it'\''s'`},
		{"linux", "/tmp/RUNNER~1/c", "/tmp/RUNNER~1/c"},
		{"linux", "~/c", "'~/c'"},
		{"windows", `C:\Users\RUNNER~1\c.toml`, `C:\Users\RUNNER~1\c.toml`},
		{"windows", `C:\Users\A B\c.toml`, `"C:\Users\A B\c.toml"`},
	} {
		if got := quoteFor(c.goos, c.in); got != c.want {
			t.Errorf("%s %q: %s", c.goos, c.in, got)
		}
	}
	if quote("x") != "x" {
		t.Fatal(quote("x"))
	}
}
