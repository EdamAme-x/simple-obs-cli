package cli

import (
	"reflect"
	"testing"
)

func TestParseOptions(t *testing.T) {
	o, rest, err := ParseOptions([]string{"scene", "--url", "ws://x", "--password=p", "A", "--json", "-o", "f", "--compact", "--no-update-notice", "-h", "--timeout", "1s", "--config", "c", "--", "--json"})
	want := Options{URL: "ws://x", Password: "p", JSON: true, Out: "f", Compact: true, NoUpdateNotice: true, Help: true, Timeout: "1s", Config: "c", Literal: 1}
	if err != nil || o != want || !reflect.DeepEqual(rest, []string{"scene", "A", "--json"}) {
		t.Fatalf("%+v %v %v", o, rest, err)
	}
	// Unknown flags are left for the command (e.g. update --check); negative numbers stay values.
	if _, rest, _ := ParseOptions([]string{"update", "--check", "-10"}); !reflect.DeepEqual(rest, []string{"update", "--check", "-10"}) {
		t.Fatal(rest)
	}
	for _, bad := range [][]string{{"--url"}, {"--json=1"}, {"-o"}} {
		if _, _, err := ParseOptions(bad); ExitCode(err) != ExitUsage {
			t.Errorf("%v: %v", bad, err)
		}
	}
}

func TestEveryFlagIsDocumented(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range flagSpecs {
		if f.usage == "" || len(f.names) == 0 {
			t.Errorf("%v undocumented", f.names)
		}
		for _, n := range f.names {
			if seen[n] {
				t.Errorf("duplicate %s", n)
			}
			seen[n] = true
		}
	}
}

func TestCommandsAreComplete(t *testing.T) {
	for _, c := range commands {
		if c.name == "" || c.summary == "" || c.run == nil {
			t.Errorf("%+v incomplete", c)
		}
		if c.name != "version" && c.help == "" {
			t.Errorf("%s has no help", c.name)
		}
		if lookupCommand(c.name) != c {
			t.Errorf("%s lookup", c.name)
		}
	}
	if lookupCommand("nope") != nil {
		t.Fatal("found nope")
	}
}

func TestTruthy(t *testing.T) {
	for _, v := range []string{"1", "true", "TRUE", "True", "yes", "on"} {
		if !truthy(v) {
			t.Error(v)
		}
	}
	for _, v := range []string{"", "0", "false", "no", "off"} {
		if truthy(v) {
			t.Error(v)
		}
	}
}

func TestErrorKinds(t *testing.T) {
	for code, kind := range map[int]string{ExitError: "error", ExitUsage: "usage", ExitConnect: "connect", ExitRejected: "rejected", 99: "error"} {
		if errorKind(code) != kind {
			t.Errorf("%d", code)
		}
	}
}
