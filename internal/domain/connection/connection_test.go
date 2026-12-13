package connection

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/valid"
)

func TestResolveDefaults(t *testing.T) {
	s, err := Resolve(nil, nil)
	if err != nil || s != (Settings{URL: "ws://127.0.0.1:4455", Timeout: 5 * time.Second, Source: "default"}) {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestResolvePriority(t *testing.T) {
	layers := []NamedLayer{
		{"flag", Layer{URL: "", Password: "", Timeout: "1s"}},
		{"env", Layer{URL: "ws://env:1", Password: "envpw"}},
		{"config file", Layer{URL: "ws://file:1", Password: "filepw", Timeout: "9s"}},
	}
	s, err := Resolve(layers, &Local{Port: 4460, AuthRequired: true, Password: "local"})
	if err != nil || s.URL != "ws://env:1" || s.Source != "env" || s.Password != "envpw" || s.Timeout != time.Second {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestResolveLocal(t *testing.T) {
	local := &Local{Port: 4460, AuthRequired: true, Password: "local"}
	s, _ := Resolve(nil, local)
	if s.URL != "ws://127.0.0.1:4460" || s.Password != "local" || s.Source != "obs settings" {
		t.Errorf("%+v", s)
	}
	s, _ = Resolve([]NamedLayer{{"flag", Layer{URL: "localhost:4460"}}}, local)
	if s.URL != "ws://localhost:4460" || s.Password != "local" {
		t.Errorf("loopback flag URL: %+v", s)
	}
	s, _ = Resolve([]NamedLayer{{"flag", Layer{URL: "ws://192.168.1.5:4455"}}}, local)
	if s.Password != "" {
		t.Error("local password used for a remote host")
	}
	s, _ = Resolve(nil, &Local{Port: 4455, AuthRequired: false, Password: "x"})
	if s.Password != "" {
		t.Error("password used although auth is off")
	}
}

func TestResolveRejectsInvalidLayers(t *testing.T) {
	cases := []struct {
		layer      Layer
		path, rule string
	}{
		{Layer{Timeout: "soon"}, "timeout", "duration"},
		{Layer{Timeout: "0s"}, "timeout", "duration"},
		{Layer{Timeout: "-1s"}, "timeout", "duration"},
		{Layer{URL: "http://h:1"}, "url", "wsurl|hostname_port"},
		{Layer{URL: "ws://"}, "url", "wsurl|hostname_port"},
		{Layer{URL: "just text"}, "url", "wsurl|hostname_port"},
	}
	for _, c := range cases {
		_, err := Resolve([]NamedLayer{{"flag", c.layer}}, nil)
		var ve *valid.Error
		if !errors.As(err, &ve) || ve.What != "flag" || ve.Fields[0].Path != c.path || ve.Fields[0].Rule != c.rule {
			t.Errorf("%+v: %v", c.layer, err)
		}
	}
	// The password never appears in errors.
	_, err := Resolve([]NamedLayer{{"env", Layer{URL: "http://x", Password: "hunter2"}}}, nil)
	if err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Fatal(err)
	}
}

func TestResolveIgnoresInvalidLocalSettings(t *testing.T) {
	for _, port := range []int{0, -1, 70000} {
		s, err := Resolve(nil, &Local{Port: port, AuthRequired: true, Password: "x"})
		if err != nil || s.Source != "default" || s.Password != "" {
			t.Errorf("port %d: %+v %v", port, s, err)
		}
	}
}

func TestIsLoopback(t *testing.T) {
	for u, want := range map[string]bool{
		"ws://localhost:1": true, "ws://127.0.0.1:1": true, "ws://[::1]:1": true, "ws://127.1.2.3": true,
		"ws://example.com": false, "ws://10.0.0.1": false, "::bad": false,
	} {
		if IsLoopback(u) != want {
			t.Errorf("IsLoopback(%s) != %v", u, want)
		}
	}
}
