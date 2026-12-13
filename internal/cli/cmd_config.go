package cli

import (
	"context"
	"fmt"
	"runtime"
	"strings"

	"github.com/EdamAme-x/simple-obs-cli/internal/infra/configfile"
)

var configCmd = &command{
	name:    "config",
	args:    "[init|path|temp]",
	summary: "Show the connection settings (init/temp: create a config file, path: show where)",
	help: `Settings are taken from, in order: flags, environment variables, the config
file, OBS's own WebSocket settings on this machine, defaults.

Subcommands:
  config          show the resolved settings and where each came from
  config path     print the config file location
  config init     create the config file (never overwrites)
  config temp     create a new config file in the temp directory and print its path

Temporary settings (scripts, CI, AI agents): do not edit the user's config file.
Run "obs-cli config temp", edit the printed file, then pass it to each command:
  obs-cli --config <file> status        or   OBS_CLI_CONFIG=<file> obs-cli status

Config file (TOML):
` + indent(configfile.Template) + `
Examples:
  obs-cli config
  obs-cli config init
  obs-cli config temp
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
			return e.out.Message(path, map[string]any{"path": path, "created": true})
		case "temp":
			return createTempConfig(e)
		case "":
			return a.showConfig(e, path)
		}
		return usagef("usage: obs-cli config [init|path|temp]")
	},
}

func createTempConfig(e *env) error {
	path, err := configfile.InitTemp()
	if err != nil {
		return err
	}
	use := "obs-cli --config " + quote(path) + " status"
	return e.out.Message(
		path+"\n\nEdit it, then pass it to each command (your own config stays untouched):\n  "+use+
			"\n  OBS_CLI_CONFIG="+quote(path)+" obs-cli status\nDelete the directory when done.",
		map[string]any{"path": path, "created": true, "temporary": true, "usage": use, "env": "OBS_CLI_CONFIG=" + path},
	)
}

// quote makes s safe to paste into the platform's usual shell.
func quote(s string) string { return quoteFor(runtime.GOOS, s) }

func quoteFor(goos, s string) string {
	if goos == "windows" { // cmd.exe and PowerShell both accept double quotes
		if strings.ContainsAny(s, " &|<>^()'%$`;,") {
			return `"` + s + `"`
		}
		return s
	}
	if strings.ContainsAny(s, " \t'\"$&;|<>()*?[]#`\\") || strings.HasPrefix(s, "~") {
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	return s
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
	text := fmt.Sprintf("url:       %s  [%s]\npassword:  %s\ntimeout:   %s\nconfig:    %s\nobs:       %s\ncache:     %s\njson:      %v\nnotice:    %v\n\n%s",
		s.URL, s.Source, pw, s.Timeout, path, obsText, a.CacheDir, e.out.JSON, a.noticeEnabled(e.opts, e.cfg), tempConfigHint)
	return e.out.Message(text, map[string]any{
		"url": s.URL, "source": s.Source, "passwordSet": s.Password != "", "timeout": s.Timeout.String(),
		"configPath": path, "obsSettings": obs, "cacheDir": a.CacheDir,
		"json": e.out.JSON, "updateNotice": a.noticeEnabled(e.opts, e.cfg),
		"hint": tempConfigHint,
	})
}

func indent(s string) string {
	return "  " + strings.ReplaceAll(strings.TrimRight(s, "\n"), "\n", "\n  ") + "\n"
}

// tempConfigHint is shown wherever settings are discussed.
const tempConfigHint = "To try other settings without changing this config: obs-cli config temp, then --config <file>."
