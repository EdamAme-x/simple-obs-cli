package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func obsSettings(t *testing.T, body string) string {
	d, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(d, "obs-studio", "plugin_config", "obs-websocket", "config.json")
	writeFile(t, p, body)
	return p
}

func TestResolveDefaults(t *testing.T) {
	env(t)
	s, err := resolve(globals{})
	if err != nil {
		t.Fatal(err)
	}
	if s.URL != "ws://127.0.0.1:4455" || s.Password != "" || s.Timeout != 5*time.Second || s.Source != "default" || s.ConfigPath != "" {
		t.Errorf("%+v", s)
	}
}

func TestResolveFromOBSSettings(t *testing.T) {
	env(t)
	obsSettings(t, `{"server_enabled":true,"server_port":4466,"auth_required":true,"server_password":"obspw"}`)
	s, _ := resolve(globals{})
	if s.URL != "ws://127.0.0.1:4466" || s.Password != "obspw" || !strings.HasPrefix(s.Source, "OBS settings") {
		t.Errorf("%+v", s)
	}
	// Explicit local URL keeps the detected password; remote hosts never get it.
	s, _ = resolve(globals{url: "localhost:4466"})
	if s.URL != "ws://localhost:4466" || s.Password != "obspw" {
		t.Errorf("%+v", s)
	}
	s, _ = resolve(globals{url: "ws://192.168.1.5:4455"})
	if s.Password != "" {
		t.Error("local password sent to remote host")
	}
	// auth disabled in OBS: no password
	obsSettings(t, `{"server_enabled":true,"server_port":4466,"auth_required":false,"server_password":"obspw"}`)
	if s, _ := resolve(globals{}); s.Password != "" {
		t.Error("password used although auth is off")
	}
}

func TestResolvePrecedence(t *testing.T) {
	home := env(t)
	obsSettings(t, `{"server_port":1111,"auth_required":true,"server_password":"obs"}`)
	writeFile(t, defaultConfigPath(), `url = "ws://127.0.0.1:2222"`+"\npassword = \"file\"\ntimeout = \"3s\"\n")
	s, _ := resolve(globals{})
	if s.URL != "ws://127.0.0.1:2222" || s.Password != "file" || s.Timeout != 3*time.Second || s.ConfigPath != defaultConfigPath() {
		t.Errorf("file: %+v", s)
	}
	t.Setenv("OBS_URL", "ws://127.0.0.1:3333")
	t.Setenv("OBS_PASSWORD", "env")
	t.Setenv("OBS_TIMEOUT", "4s")
	s, _ = resolve(globals{})
	if s.URL != "ws://127.0.0.1:3333" || s.Password != "env" || s.Timeout != 4*time.Second {
		t.Errorf("env: %+v", s)
	}
	s, _ = resolve(globals{url: "ws://127.0.0.1:4444", password: "flag", timeout: "1s"})
	if s.URL != "ws://127.0.0.1:4444" || s.Password != "flag" || s.Timeout != time.Second {
		t.Errorf("flags: %+v", s)
	}
	// --config and OBS_CLI_CONFIG replace the default file
	other := filepath.Join(home, "other.toml")
	writeFile(t, other, `url = "ws://h:5555"`)
	t.Setenv("OBS_URL", "")
	t.Setenv("OBS_CLI_CONFIG", other)
	if s, _ := resolve(globals{}); s.URL != "ws://h:5555" || s.ConfigPath != other {
		t.Errorf("OBS_CLI_CONFIG: %+v", s)
	}
	t.Setenv("OBS_CLI_CONFIG", "")
	if s, _ := resolve(globals{config: other}); s.URL != "ws://h:5555" {
		t.Errorf("--config: %+v", s)
	}
}

func TestResolveErrors(t *testing.T) {
	home := env(t)
	if _, err := resolve(globals{config: filepath.Join(home, "missing.toml")}); err == nil {
		t.Error("missing explicit config accepted")
	}
	writeFile(t, defaultConfigPath(), "url = [")
	if _, err := resolve(globals{}); err == nil {
		t.Error("invalid TOML accepted")
	}
	writeFile(t, defaultConfigPath(), `timeout = "soon"`)
	if _, err := resolve(globals{}); err == nil {
		t.Error("invalid timeout accepted")
	}
	writeFile(t, defaultConfigPath(), `unknown = 1`)
	if _, err := resolve(globals{}); err != nil {
		t.Errorf("unknown keys should be ignored: %v", err)
	}
}

func TestIsLoopback(t *testing.T) {
	for u, want := range map[string]bool{
		"ws://localhost:1": true, "ws://127.0.0.1:1": true, "ws://[::1]:1": true, "ws://127.1.2.3": true,
		"ws://example.com": false, "ws://10.0.0.1": false, "::bad": false,
	} {
		if isLoopback(u) != want {
			t.Errorf("isLoopback(%s) != %v", u, want)
		}
	}
}

func TestConfigCommand(t *testing.T) {
	env(t)
	if out := mustRun(t, "config", "path"); strings.TrimSpace(out) != defaultConfigPath() {
		t.Error(out)
	}
	out := mustRun(t, "config")
	if !strings.Contains(out, "ws://127.0.0.1:4455  [default]") || !strings.Contains(out, "settings not found") || !strings.Contains(out, "password: (none)") {
		t.Error(out)
	}
	if out := mustRun(t, "config", "init"); strings.TrimSpace(out) != defaultConfigPath() {
		t.Error(out)
	}
	if b, _ := os.ReadFile(defaultConfigPath()); string(b) != configTemplate {
		t.Error("template not written")
	}
	if r := runApp(t, "", "config", "init"); r.code != 1 || !strings.Contains(r.stderr, "already exists") {
		t.Errorf("%+v", r)
	}
	p := obsSettings(t, `{"server_enabled":false,"server_port":4455,"auth_required":true,"server_password":"x"}`)
	out = mustRun(t, "config")
	if !strings.Contains(out, p) || !strings.Contains(out, "enabled=false") || !strings.Contains(out, "password: (set)") {
		t.Error(out)
	}
	// The hint tells the user to enable the server when OBS has it off.
	if r := runApp(t, "", "--url", "ws://127.0.0.1:1", "get-version"); !strings.Contains(r.stderr, "Enable WebSocket server") {
		t.Errorf("%+v", r)
	}
	custom := filepath.Join(t.TempDir(), "sub", "c.toml")
	if out := mustRun(t, "--config", custom, "config", "init"); strings.TrimSpace(out) != custom {
		t.Error(out)
	}
	if out := mustRun(t, "--config", custom, "config", "path"); strings.TrimSpace(out) != custom {
		t.Error(out)
	}
}
