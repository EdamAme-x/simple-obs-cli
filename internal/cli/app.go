// Package cli is obs-cli's command-line interface: it parses arguments,
// calls the use cases and renders their results.
package cli

import (
	"context"
	"io"
	"os"

	"github.com/EdamAme-x/simple-obs-cli/internal/infra/configfile"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

// App is the CLI with its dependencies; main wires the real ones, tests fakes.
type App struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	Getenv         func(string) string

	Version  string // e.g. v1.2.3, or dev
	Platform string // update asset key, e.g. linux_amd64
	// Executable returns the binary that `update` replaces.
	Executable func() (string, error)
	CacheDir   string

	Connector *usecase.Connector
	Protocols *usecase.ProtocolService
	Updater   *usecase.Updater
	Notifier  *usecase.Notifier
}

// Main runs the CLI and returns the process exit code.
func (a *App) Main(ctx context.Context, args []string) int {
	return a.run(ctx, args)
}

func (a *App) getenv(k string) string {
	if a.Getenv == nil {
		return os.Getenv(k)
	}
	return a.Getenv(k)
}

// env is everything a command needs for one invocation.
type env struct {
	opts   Options
	cfg    configfile.Config
	out    *Printer
	cfgErr error
}

func (a *App) run(ctx context.Context, args []string) int {
	opts, rest, perr := ParseOptions(args)
	cfg, cfgErr := a.loadConfig(opts)
	e := &env{opts: opts, cfg: cfg, cfgErr: cfgErr}
	e.out = &Printer{Out: a.Stdout, Err: a.Stderr, JSON: a.jsonMode(opts, cfg), Compact: opts.Compact}

	name := ""
	if len(rest) > 0 {
		name, rest = rest[0], rest[1:]
	}
	cmd := lookupCommand(name)

	pending := a.startNotice(ctx, e, cmd)
	err := perr
	if err == nil {
		err = a.dispatch(ctx, e, cmd, name, rest)
	}
	code := ExitCode(err)
	if err != nil {
		e.out.Error(err, code)
	}
	if pending != nil {
		if n, ok := pending.Wait(); ok {
			e.out.Notice(n)
		}
	}
	return code
}

func (a *App) dispatch(ctx context.Context, e *env, cmd *command, name string, args []string) error {
	switch {
	case name == "":
		return a.printUsage(ctx, e)
	case e.opts.Help:
		return a.helpTopic(ctx, e, []string{name})
	case cmd != nil:
		if e.cfgErr != nil && !cmd.ignoresConfigErrors {
			return e.cfgErr
		}
		return cmd.run(a, ctx, e, args)
	default:
		if e.cfgErr != nil {
			return e.cfgErr
		}
		return a.runRequest(ctx, e, name, args, false)
	}
}

func (a *App) jsonMode(o Options, cfg configfile.Config) bool {
	return o.JSON || truthy(a.getenv("OBS_CLI_JSON")) || (cfg.JSON != nil && *cfg.JSON)
}

func (a *App) noticeEnabled(o Options, cfg configfile.Config) bool {
	return !o.NoUpdateNotice && !truthy(a.getenv("OBS_CLI_NO_UPDATE_NOTICE")) && (cfg.UpdateNotice == nil || *cfg.UpdateNotice)
}

func (a *App) startNotice(ctx context.Context, e *env, cmd *command) *usecase.PendingNotice {
	if a.Notifier == nil || (cmd != nil && cmd.noNotice) {
		return nil
	}
	return a.Notifier.Start(ctx, a.Version, a.noticeEnabled(e.opts, e.cfg))
}

func (a *App) configPath(o Options) (string, bool) {
	if o.Config != "" {
		return o.Config, true
	}
	if p := a.getenv("OBS_CLI_CONFIG"); p != "" {
		return p, true
	}
	return configfile.DefaultPath(), false
}

func (a *App) loadConfig(o Options) (configfile.Config, error) {
	path, explicit := a.configPath(o)
	cfg, _, err := configfile.Load(path, explicit)
	return cfg, err
}

func truthy(v string) bool {
	switch v {
	case "1", "true", "TRUE", "True", "yes", "on":
		return true
	}
	return false
}
