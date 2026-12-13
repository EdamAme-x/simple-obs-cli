package cli

import (
	"context"
	"time"
)

// updateCheckCmdName is the hidden command the update notice spawns in the
// background so that no user command waits for the network.
const updateCheckCmdName = "__update-check"

var updateCheckCmd = &command{
	name:                updateCheckCmdName,
	noNotice:            true,
	ignoresConfigErrors: true,
	run: func(a *App, ctx context.Context, _ *env, _ []string) error {
		if a.Notifier == nil {
			return nil
		}
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		_ = a.Notifier.CheckNow(ctx, a.Version) // best effort, silent
		return nil
	},
}

// UpdateCheckArgs are the arguments that run the background update check.
func UpdateCheckArgs() []string { return []string{updateCheckCmdName} }
