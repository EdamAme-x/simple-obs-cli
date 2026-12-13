package cli

import "context"

var versionCmd = &command{
	name:                "version",
	summary:             "Print the obs-cli version",
	ignoresConfigErrors: true,
	run: func(a *App, _ context.Context, e *env, args []string) error {
		if len(args) > 0 {
			return usagef("usage: obs-cli version")
		}
		return e.out.Message(a.Version, map[string]string{"version": a.Version, "platform": a.Platform})
	},
}
