// Package obslocal reads OBS's own obs-websocket settings on this machine.
package obslocal

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/connection"
)

// Detector implements usecase.LocalSettings.
type Detector struct {
	// Paths overrides the candidate locations (tests).
	Paths []string
}

// Candidates lists where OBS keeps plugin_config/obs-websocket/config.json.
func Candidates() []string {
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

// Detect returns the first readable settings file, or nil.
func (d Detector) Detect() *connection.Local {
	paths := d.Paths
	if paths == nil {
		paths = Candidates()
	}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var raw struct {
			ServerEnabled bool   `json:"server_enabled"`
			ServerPort    int    `json:"server_port"`
			AuthRequired  bool   `json:"auth_required"`
			Password      string `json:"server_password"`
		}
		if json.Unmarshal(b, &raw) != nil {
			continue
		}
		if raw.ServerPort == 0 {
			raw.ServerPort = connection.DefaultPort
		}
		return &connection.Local{Path: p, ServerEnabled: raw.ServerEnabled, Port: raw.ServerPort, AuthRequired: raw.AuthRequired, Password: raw.Password}
	}
	return nil
}
