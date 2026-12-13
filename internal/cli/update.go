package cli

import (
	"context"
	"flag"
	"io"
	"os"

	"github.com/EdamAme-x/simple-obs-cli/internal/update"
)

func (a *App) cmdUpdate(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	check := fs.Bool("check", false, "only report whether an update is available")
	force := fs.Bool("force", false, "install even if not newer (reinstall / downgrade)")
	to := fs.String("to", "", "install a specific version, e.g. v1.2.3")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return usagef("usage: obs-cli update [--check] [--force] [--to vX.Y.Z]")
	}
	base := os.Getenv("OBS_CLI_DIST_URL")
	if base == "" {
		base = update.DefaultBaseURL
	}
	m, err := update.Fetch(ctx, a.httpClient(), update.ManifestURL(base, *to))
	if err != nil {
		return err
	}
	newer := update.Newer(a.Version, m.Version)
	if *check {
		return a.printJSON(globals{}, map[string]any{"current": a.Version, "latest": m.Version, "updateAvailable": newer})
	}
	if !newer && !*force && *to == "" {
		if update.Canonical(a.Version) == m.Version {
			a.printf("obs-cli %s is up to date\n", a.Version)
		} else {
			a.printf("obs-cli %s is not a release build (latest: %s); use --force to install it\n", a.Version, m.Version)
		}
		return nil
	}
	asset, err := m.Asset(a.Platform)
	if err != nil {
		return err
	}
	target := ""
	if a.Executable != nil {
		if target, err = a.Executable(); err != nil {
			return err
		}
	}
	if err := update.Apply(ctx, a.httpClient(), asset, target); err != nil {
		return err
	}
	a.printf("updated obs-cli %s -> %s\n", a.Version, m.Version)
	return nil
}
