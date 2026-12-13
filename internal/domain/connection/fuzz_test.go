package connection

import (
	"strings"
	"testing"
)

func FuzzResolve(f *testing.F) {
	f.Add("ws://h:1", "pw", "1s", 4455, true)
	f.Add("localhost:4460", "", "", 0, false)
	f.Add("", "", "-1s", 1, true)
	f.Fuzz(func(t *testing.T, url, pw, timeout string, port int, auth bool) {
		local := &Local{Port: port, AuthRequired: auth, Password: "local", ServerEnabled: true}
		s, err := Resolve([]NamedLayer{{"flag", Layer{URL: url, Password: pw, Timeout: timeout}}}, local)
		if err != nil {
			return
		}
		if s.Timeout <= 0 || !strings.Contains(s.URL, "://") || s.Source == "" {
			t.Fatalf("%+v", s)
		}
		if s.Password == "local" && pw != "local" && !IsLoopback(s.URL) {
			t.Fatalf("local password sent to %s", s.URL)
		}
	})
}

func TestResolveSources(t *testing.T) {
	for _, c := range []struct {
		layers []NamedLayer
		local  *Local
		want   string
	}{
		{nil, nil, "default"},
		{nil, &Local{Port: 1}, "obs settings"},
		{[]NamedLayer{{"env", Layer{URL: "ws://e"}}}, &Local{Port: 1}, "env"},
		{[]NamedLayer{{"flag", Layer{}}, {"config file", Layer{URL: "ws://c"}}}, nil, "config file"},
	} {
		if s, _ := Resolve(c.layers, c.local); s.Source != c.want {
			t.Errorf("%+v: %s", c, s.Source)
		}
	}
}

func TestResolveKeepsScheme(t *testing.T) {
	for in, want := range map[string]string{"wss://h:1": "wss://h:1", "h:1": "ws://h:1", "ws://h": "ws://h"} {
		if s, _ := Resolve([]NamedLayer{{"flag", Layer{URL: in}}}, nil); s.URL != want {
			t.Errorf("%s: %s", in, s.URL)
		}
	}
}
