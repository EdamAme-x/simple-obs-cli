// Command obs-cli controls OBS Studio over obs-websocket v5.
package main

import (
	"context"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"

	"github.com/EdamAme-x/simple-obs-cli/internal/cli"
	"github.com/EdamAme-x/simple-obs-cli/internal/update"
)

var version = "dev" // set by -ldflags "-X main.version=..."

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	app := &cli.App{
		Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
		Version:    buildVersion(),
		Executable: os.Executable,
		Platform:   update.Platform(runtime.GOOS, runtime.GOARCH),
	}
	code := app.Main(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}

func buildVersion() string {
	if version == "dev" {
		if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			return bi.Main.Version
		}
	}
	return version
}
