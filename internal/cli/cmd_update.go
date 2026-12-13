package cli

import (
	"context"
	"flag"
	"io"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/release"
)

var updateCmd = &command{
	name:    "update",
	args:    "[--check|--force|--to V]",
	summary: "Update obs-cli to the latest release (verifies SHA-256)",
	help: `Downloads the release for this platform, verifies its SHA-256 and replaces
the running binary.

  --check        only report whether an update is available
  --force        reinstall even if up to date (or on a development build)
  --to vX.Y.Z    install a specific version (also downgrades)

While a newer release exists, every command prints a notice on stderr
(hide it with --no-update-notice or OBS_CLI_NO_UPDATE_NOTICE=1).

Examples:
  obs-cli update
  obs-cli update --check --json
`,
	noNotice: true,
	run: func(a *App, ctx context.Context, e *env, args []string) error {
		fs := flag.NewFlagSet("update", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		check := fs.Bool("check", false, "")
		force := fs.Bool("force", false, "")
		to := fs.String("to", "", "")
		if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
			return usagef("usage: obs-cli update [--check] [--force] [--to vX.Y.Z]")
		}
		plan, err := a.Updater.Plan(ctx, a.Version, *to, *force)
		if err != nil {
			return err
		}
		if *check {
			return e.out.Value(map[string]any{"current": a.Version, "latest": plan.Target.Version, "updateAvailable": plan.Newer})
		}
		if !plan.Required {
			msg := "obs-cli " + a.Version + " is up to date"
			if !release.IsRelease(a.Version) || release.Canonical(a.Version) != plan.Target.Version {
				msg = "obs-cli " + a.Version + " is not a release build (latest: " + plan.Target.Version + "); use --force to install it"
			}
			return e.out.Message(msg, map[string]any{"updated": false, "current": a.Version, "latest": plan.Target.Version})
		}
		target := ""
		if a.Executable != nil {
			if target, err = a.Executable(); err != nil {
				return err
			}
		}
		if err := a.Updater.Apply(ctx, plan, target); err != nil {
			return err
		}
		return e.out.Message("updated obs-cli "+a.Version+" -> "+plan.Target.Version,
			map[string]any{"updated": true, "from": a.Version, "to": plan.Target.Version})
	},
}
