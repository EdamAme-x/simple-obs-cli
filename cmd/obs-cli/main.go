// Command obs-cli is a simple CLI for OBS Studio (obs-websocket v5).
//
// main is the composition root: it wires infrastructure into the use cases
// and the CLI. Everything else lives under internal/.
package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/cli"
	"github.com/EdamAme-x/simple-obs-cli/internal/domain/release"
	"github.com/EdamAme-x/simple-obs-cli/internal/domain/updatecheck"
	"github.com/EdamAme-x/simple-obs-cli/internal/infra/binreplace"
	"github.com/EdamAme-x/simple-obs-cli/internal/infra/filecache"
	"github.com/EdamAme-x/simple-obs-cli/internal/infra/obslocal"
	"github.com/EdamAme-x/simple-obs-cli/internal/infra/obsws"
	"github.com/EdamAme-x/simple-obs-cli/internal/infra/protocolsrc"
	"github.com/EdamAme-x/simple-obs-cli/internal/infra/releasesrc"
	"github.com/EdamAme-x/simple-obs-cli/internal/infra/spawn"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

var version = "dev" // set by -ldflags "-X main.version=..."

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := newApp().Main(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}

func newApp() *cli.App {
	cacheDir := os.Getenv("OBS_CLI_CACHE_DIR")
	if cacheDir == "" {
		cacheDir = filecache.DefaultPath()
	}
	cache := filecache.Dir{Path: cacheDir}
	httpc := &http.Client{Timeout: 5 * time.Minute}
	releases := releasesrc.Source{Client: httpc, BaseURL: os.Getenv("OBS_CLI_DIST_URL")}
	platform := release.Platform(runtime.GOOS, runtime.GOARCH)
	return &cli.App{
		Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Getenv: os.Getenv,
		Version:    buildVersion(),
		Platform:   platform,
		Executable: os.Executable,
		CacheDir:   cacheDir,
		Connector:  &usecase.Connector{Dialer: obsws.Dialer{}, Local: obslocal.Detector{}},
		Protocols: &usecase.ProtocolService{
			Source:       protocolsrc.Source{Client: httpc, URLTemplate: os.Getenv("OBS_CLI_PROTOCOL_URL")},
			Cache:        cache,
			Now:          time.Now,
			LatestTTL:    24 * time.Hour,
			FetchTimeout: 3 * time.Second,
		},
		Updater: &usecase.Updater{Releases: releases, Replacer: binreplace.Replacer{}, Platform: platform},
		Notifier: &usecase.Notifier{
			Releases: releases, Cache: cache, Now: time.Now, Policy: updatecheck.DefaultPolicy,
			CheckTimeout: 10 * time.Second, Grace: 800 * time.Millisecond,
			// Check in a detached process: commands never wait for GitHub.
			Spawn: func() error { return spawn.Detached(cli.UpdateCheckArgs()...) },
		},
	}
}

func buildVersion() string {
	if version == "dev" {
		if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			return bi.Main.Version
		}
	}
	return version
}
