package obslocal

import (
	"os"
	"path/filepath"
	"testing"
)

func isolate(t *testing.T) string {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("AppData", filepath.Join(home, "AppData", "Roaming"))
	return home
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestDetect(t *testing.T) {
	isolate(t)
	if (Detector{}).Detect() != nil {
		t.Fatal("detected settings in an empty home")
	}
	p := Candidates()[0]
	write(t, p, `{"server_enabled":true,"server_port":4460,"auth_required":true,"server_password":"abc"}`)
	l := Detector{}.Detect()
	if l == nil || l.Path != p || l.Port != 4460 || !l.AuthRequired || l.Password != "abc" || !l.ServerEnabled {
		t.Fatalf("got %+v", l)
	}
}

func TestDetectFallbacks(t *testing.T) {
	home := isolate(t)
	c := Candidates()
	if len(c) != 3 {
		t.Fatalf("candidates %v", c)
	}
	flat := filepath.Join(home, ".var", "app", "com.obsproject.Studio", "config", "obs-studio", "plugin_config", "obs-websocket", "config.json")
	snap := filepath.Join(home, "snap", "obs-studio", "current", ".config", "obs-studio", "plugin_config", "obs-websocket", "config.json")
	if c[1] != flat || c[2] != snap {
		t.Fatalf("paths %v", c)
	}
	write(t, c[0], `{broken`)
	write(t, flat, `{"server_enabled":false}`)
	l := Detector{}.Detect()
	if l == nil || l.Path != flat || l.Port != 4455 || l.ServerEnabled {
		t.Fatalf("got %+v", l)
	}
}

func TestDetectPathsOverride(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "c.json")
	write(t, p, `{"server_port":1}`)
	if l := (Detector{Paths: []string{filepath.Join(dir, "missing"), p}}).Detect(); l == nil || l.Port != 1 {
		t.Fatalf("got %+v", l)
	}
	if (Detector{Paths: []string{}}).Detect() != nil {
		t.Fatal("empty path list must detect nothing")
	}
}
