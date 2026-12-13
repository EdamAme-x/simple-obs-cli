package obs

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// LocalConfig is OBS's own obs-websocket settings (plugin_config/obs-websocket/config.json).
type LocalConfig struct {
	Path          string `json:"-"`
	ServerEnabled bool   `json:"server_enabled"`
	ServerPort    int    `json:"server_port"`
	AuthRequired  bool   `json:"auth_required"`
	Password      string `json:"server_password"`
}

// ConfigCandidates lists where OBS keeps obs-websocket's config on this machine.
func ConfigCandidates() []string {
	rel := filepath.Join("obs-studio", "plugin_config", "obs-websocket", "config.json")
	var dirs []string
	if d, err := os.UserConfigDir(); err == nil { // %APPDATA%, ~/Library/Application Support, $XDG_CONFIG_HOME
		dirs = append(dirs, d)
	}
	if h, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs,
			filepath.Join(h, ".var", "app", "com.obsproject.Studio", "config"), // Flatpak
			filepath.Join(h, "snap", "obs-studio", "current", ".config"),       // Snap
		)
	}
	out := make([]string, len(dirs))
	for i, d := range dirs {
		out[i] = filepath.Join(d, rel)
	}
	return out
}

// DetectLocal reads the first OBS websocket config found, or nil.
func DetectLocal() *LocalConfig {
	for _, p := range ConfigCandidates() {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		c := &LocalConfig{Path: p, ServerPort: 4455}
		if json.Unmarshal(b, c) == nil {
			return c
		}
	}
	return nil
}
