// Package configfile reads obs-cli's TOML config file.
package configfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/valid"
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
	URL          string `toml:"url" validate:"omitempty,wsurl"`
	Password     string `toml:"password"`
	Timeout      string `toml:"timeout" validate:"omitempty,duration"`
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
// loaded reports whether a file was read. Unknown keys (usually typos) and
// invalid values are errors, so a mistake never silently falls back.
func Load(path string, explicit bool) (cfg Config, loaded bool, err error) {
	md, err := toml.DecodeFile(path, &cfg)
	switch {
	case errors.Is(err, fs.ErrNotExist) && !explicit:
		return Config{}, false, nil
	case err != nil:
		return Config{}, false, fmt.Errorf("config %s: %w", path, err)
	}
	if keys := md.Undecoded(); len(keys) > 0 {
		names := make([]string, len(keys))
		for i, k := range keys {
			names[i] = k.String()
		}
		return Config{}, false, fmt.Errorf("config %s: unknown key(s) %s (known: url, password, timeout, json, update_notice)", path, strings.Join(names, ", "))
	}
	if err := valid.Struct("config "+path, &cfg); err != nil {
		return Config{}, false, err
	}
	return cfg, true, nil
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
