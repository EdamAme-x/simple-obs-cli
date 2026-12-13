package cli

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/EdamAme-x/simple-obs-cli/internal/obs"
)

const configTemplate = `# obs-cli config. Leave a value out to auto-detect it from OBS's own
# WebSocket settings (Tools > WebSocket Server Settings).
# url = "ws://127.0.0.1:4455"
# password = ""
# timeout = "5s"
`

type fileConfig struct {
	URL      string `toml:"url"`
	Password string `toml:"password"`
	Timeout  string `toml:"timeout"`
}

type settings struct {
	URL, Password string
	Timeout       time.Duration
	ConfigPath    string // file actually loaded ("" if none)
	Source        string // where url/password came from
	Local         *obs.LocalConfig
}

func defaultConfigPath() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return "obs-cli.toml"
	}
	return filepath.Join(d, "obs-cli", "config.toml")
}

// resolve merges, highest first: flags > env > config file > OBS's own config > defaults.
func resolve(g globals) (*settings, error) {
	s := &settings{Timeout: 5 * time.Second}
	path, explicit := g.config, g.config != ""
	if !explicit {
		path, explicit = os.Getenv("OBS_CLI_CONFIG"), os.Getenv("OBS_CLI_CONFIG") != ""
	}
	if !explicit {
		path = defaultConfigPath()
	}
	var fc fileConfig
	if _, err := toml.DecodeFile(path, &fc); err == nil {
		s.ConfigPath = path
	} else if explicit || !os.IsNotExist(err) {
		return nil, fmt.Errorf("config %s: %w", path, err)
	}

	s.URL = first(g.url, os.Getenv("OBS_URL"), fc.URL)
	s.Password = first(g.password, os.Getenv("OBS_PASSWORD"), fc.Password)
	if t := first(g.timeout, os.Getenv("OBS_TIMEOUT"), fc.Timeout); t != "" {
		d, err := time.ParseDuration(t)
		if err != nil {
			return nil, fmt.Errorf("timeout: %w", err)
		}
		s.Timeout = d
	}
	s.Source = "config"

	s.Local = obs.DetectLocal()
	if s.URL == "" {
		port := 4455
		if s.Local != nil {
			port = s.Local.ServerPort
			s.Source = "OBS settings (" + s.Local.Path + ")"
		} else {
			s.Source = "default"
		}
		s.URL = "ws://127.0.0.1:" + strconv.Itoa(port)
	}
	if !strings.Contains(s.URL, "://") {
		s.URL = "ws://" + s.URL
	}
	if s.Password == "" && s.Local != nil && s.Local.AuthRequired && isLoopback(s.URL) {
		s.Password = s.Local.Password
	}
	return s, nil
}

func isLoopback(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	h := u.Hostname()
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func first(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

func (a *App) cmdConfig(g globals, args []string) error {
	sub := ""
	if len(args) > 0 {
		sub = args[0]
	}
	switch sub {
	case "path":
		a.println(first(g.config, os.Getenv("OBS_CLI_CONFIG"), defaultConfigPath()))
		return nil
	case "init":
		p := first(g.config, os.Getenv("OBS_CLI_CONFIG"), defaultConfigPath())
		if _, err := os.Stat(p); err == nil {
			return fmt.Errorf("%s already exists", p)
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(configTemplate), 0o600); err != nil {
			return err
		}
		a.println(p)
		return nil
	case "":
	default:
		return usagef("usage: obs-cli config [init|path]")
	}
	s, err := resolve(g)
	if err != nil {
		return err
	}
	pw := "(none)"
	if s.Password != "" {
		pw = "(set)"
	}
	a.printf("url:      %s  [%s]\npassword: %s\ntimeout:  %s\nconfig:   %s\n", s.URL, s.Source, pw, s.Timeout, first(s.ConfigPath, "(none, "+defaultConfigPath()+")"))
	if s.Local != nil {
		a.printf("obs:      %s (enabled=%v auth=%v port=%d)\n", s.Local.Path, s.Local.ServerEnabled, s.Local.AuthRequired, s.Local.ServerPort)
	} else {
		a.println("obs:      settings not found on this machine")
	}
	return nil
}

func (a *App) printf(format string, v ...any) { fmt.Fprintf(a.Stdout, format, v...) }
func (a *App) println(v ...any)               { fmt.Fprintln(a.Stdout, v...) }
