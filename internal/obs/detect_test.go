package obs

import (
	"os"
	"path/filepath"
	"testing"
)

// isolate points every per-user directory lookup at a temp dir.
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

func TestDetectLocal(t *testing.T) {
	isolate(t)
	if DetectLocal() != nil {
		t.Fatal("detected config in empty home")
	}
	p := ConfigCandidates()[0]
	write(t, p, `{"server_enabled":true,"server_port":4460,"auth_required":true,"server_password":"abc"}`)
	c := DetectLocal()
	if c == nil || c.Path != p || c.ServerPort != 4460 || !c.AuthRequired || c.Password != "abc" || !c.ServerEnabled {
		t.Fatalf("got %+v", c)
	}
}

func TestDetectDefaultsAndFallbacks(t *testing.T) {
	home := isolate(t)
	cands := ConfigCandidates()
	if len(cands) != 3 {
		t.Fatalf("candidates %v", cands)
	}
	// Invalid primary is skipped; Flatpak location is used; missing port defaults to 4455.
	write(t, cands[0], `{broken`)
	flat := filepath.Join(home, ".var", "app", "com.obsproject.Studio", "config", "obs-studio", "plugin_config", "obs-websocket", "config.json")
	if cands[1] != flat {
		t.Fatalf("flatpak path %s", cands[1])
	}
	write(t, flat, `{"server_enabled":false}`)
	c := DetectLocal()
	if c == nil || c.Path != flat || c.ServerPort != 4455 || c.ServerEnabled {
		t.Fatalf("got %+v", c)
	}
}
