package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/EdamAme-x/simple-obs-cli/internal/infra/configfile"
)

var configCmd = &command{
	name:    "config",
	args:    "[init|path]",
	summary: "Show the connection settings; init: create the config file; path: print its location",
	help: `Settings are taken from, in order: flags, environment variables, the config
file, OBS's own WebSocket settings on this machine, defaults.

Config file (TOML):
` + indent(configfile.Template) + `
Examples:
  obs-cli config
  obs-cli config init
  obs-cli --config remote.toml status
`,
	ignoresConfigErrors: true,
	run: func(a *App, _ context.Context, e *env, args []string) error {
		path, _ := a.configPath(e.opts)
		switch strings.Join(args, " ") {
		case "path":
			return e.out.Message(path, map[string]string{"path": path})
		case "init":
			if err := configfile.Init(path); err != nil {
				return err
			}
			return e.out.Message(path, map[string]string{"path": path, "created": "true"})
		case "":
			return a.showConfig(e, path)
		}
		return usagef("usage: obs-cli config [init|path]")
	},
}

func (a *App) showConfig(e *env, path string) error {
	if e.cfgErr != nil {
		return e.cfgErr
	}
	s, local, err := a.Connector.Resolve(a.layers(e))
	if err != nil {
		return err
	}
	pw := "(none)"
	if s.Password != "" {
		pw = "(set)"
	}
	obs := map[string]any{"found": local != nil}
	obsText := "not found on this machine"
	if local != nil {
		obs = map[string]any{"found": true, "path": local.Path, "enabled": local.ServerEnabled, "authRequired": local.AuthRequired, "port": local.Port}
		obsText = fmt.Sprintf("%s (enabled=%v auth=%v port=%d)", local.Path, local.ServerEnabled, local.AuthRequired, local.Port)
	}
	text := fmt.Sprintf("url:       %s  [%s]\npassword:  %s\ntimeout:   %s\nconfig:    %s\nobs:       %s\ncache:     %s\njson:      %v\nnotice:    %v",
		s.URL, s.Source, pw, s.Timeout, path, obsText, a.CacheDir, e.out.JSON, a.noticeEnabled(e.opts, e.cfg))
	return e.out.Message(text, map[string]any{
		"url": s.URL, "source": s.Source, "passwordSet": s.Password != "", "timeout": s.Timeout.String(),
		"configPath": path, "obsSettings": obs, "cacheDir": a.CacheDir,
		"json": e.out.JSON, "updateNotice": a.noticeEnabled(e.opts, e.cfg),
	})
}

func indent(s string) string {
	return "  " + strings.ReplaceAll(strings.TrimRight(s, "\n"), "\n", "\n  ") + "\n"
}
