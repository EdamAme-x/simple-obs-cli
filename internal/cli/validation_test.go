package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Invalid settings fail fast with a message naming the source, field and rule.
func TestInvalidSettingsAreReported(t *testing.T) {
	x := newH(t)
	cfg := func(body string) string {
		p := filepath.Join(t.TempDir(), "c.toml")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cases := []struct {
		name string
		code int
		args []string
		env  map[string]string
		want string
	}{
		{"flag timeout", 2, []string{"status", "--timeout", "0s"}, nil, "flag: timeout must be a positive duration"},
		{"flag url", 2, []string{"status", "--url", "http://h:1"}, nil, "flag: url must"},
		{"env timeout", 1, []string{"status"}, map[string]string{"OBS_TIMEOUT": "soon"}, `env: timeout must be a positive duration like 5s or 500ms (got "soon")`},
		{"env url", 1, []string{"status"}, map[string]string{"OBS_URL": "ftp://x"}, "env: url"},
		{"config url", 1, []string{"status", "--config", cfg(`url = "http://h"`)}, nil, "url must be a ws:// or wss:// URL"},
		{"config timeout", 1, []string{"status", "--config", cfg(`timeout = "-5s"`)}, nil, "timeout must be a positive duration"},
		{"config typo", 1, []string{"status", "--config", cfg(`urll = "ws://h:1"`)}, nil, "unknown key(s) urll"},
		{"config wrong type", 1, []string{"status", "--config", cfg(`json = "yes"`)}, nil, "config"},
	}
	for _, c := range cases {
		for k, v := range c.env {
			x.Env[k] = v
		}
		r := x.fail(c.code, c.args...)
		if !strings.Contains(r.Err, c.want) {
			t.Errorf("%s: %s", c.name, r.Err)
		}
		for k := range c.env {
			delete(x.Env, k)
		}
		x.Env["OBS_URL"] = x.OBS.URL
	}
}

func TestPasswordNeverInErrors(t *testing.T) {
	x := newH(t)
	r := x.fail(2, "status", "--url", "http://h", "--password", "hunter2", "--json")
	if strings.Contains(r.Err, "hunter2") {
		t.Fatal(r.Err)
	}
	p := filepath.Join(t.TempDir(), "c.toml")
	if err := os.WriteFile(p, []byte("password = \"hunter2\"\nurl = \"bad\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := x.fail(1, "status", "--config", p); strings.Contains(r.Err, "hunter2") {
		t.Fatal(r.Err)
	}
}

func TestHostPortURLIsAccepted(t *testing.T) {
	x := newH(t)
	hostport := strings.TrimPrefix(x.OBS.URL, "ws://")
	x.ok("get-version", "--url", hostport)
}

// A corrupt or edited cache never breaks a command.
func TestCorruptCacheIsIgnored(t *testing.T) {
	x := newH(t)
	x.Version = "v1.0.0"
	if err := os.MkdirAll(x.Cache, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"update-check.json": `{"latest":"not-a-version","checked_at":"2099-01-01T00:00:00Z"}`,
		"server.json":       `{"obsWebSocketVersion":"","availableRequests":[""]}`,
	} {
		if err := os.WriteFile(filepath.Join(x.Cache, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r := x.ok("get-version")
	if !strings.Contains(r.Err, "v9.9.9 is available") {
		t.Fatalf("corrupt update state must be re-checked:\n%s", r.Err)
	}
}
