// Package configfile reads obs-cli's TOML config file.
package configfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// Template is written by `obs-cli config init`.
const Template = `# obs-cli configuration. Remove the leading "# " to set a value.
# Values left unset are detected from OBS's own WebSocket settings.

# url = "ws://127.0.0.1:4455"   # obs-websocket address
# password = ""                 # obs-websocket password
# timeout = "5s"                # connect / request timeout
# json = false                  # JSON-only output (same as --json)
# update_notice = true          # show "new version available" (same as --no-update-notice when false)
`

// Config is the file's content. Pointers distinguish "unset" from false.
type Config struct {
	URL          string `toml:"url"`
	Password     string `toml:"password"`
	Timeout      string `toml:"timeout"`
	JSON         *bool  `toml:"json"`
	UpdateNotice *bool  `toml:"update_notice"`
}

// DefaultPath is <user config dir>/obs-cli/config.toml.
func DefaultPath() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return "obs-cli.toml"
	}
	return filepath.Join(d, "obs-cli", "config.toml")
}

// Load reads path. A missing file is fine unless it was named explicitly.
// loaded reports whether a file was read.
func Load(path string, explicit bool) (cfg Config, loaded bool, err error) {
	_, err = toml.DecodeFile(path, &cfg)
	switch {
	case err == nil:
		return cfg, true, nil
	case errors.Is(err, fs.ErrNotExist) && !explicit:
		return Config{}, false, nil
	default:
		return Config{}, false, fmt.Errorf("config %s: %w", path, err)
	}
}

// Init writes the template to path, refusing to overwrite.
func Init(path string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(Template), 0o600)
}

// InitTemp writes the template to a new private directory under the system
// temp dir and returns the file's path. Each call creates a fresh file, so
// scripts and agents can change settings without touching the user's config.
func InitTemp() (string, error) {
	dir, err := os.MkdirTemp("", "obs-cli-")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "config.toml")
	if err := Init(path); err != nil {
		return "", err
	}
	return path, nil
}
