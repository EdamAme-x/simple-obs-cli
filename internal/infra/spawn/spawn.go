// Package spawn starts a background copy of obs-cli that outlives the command.
package spawn

import (
	"context"
	"os"
	"os/exec"
)

// Detached starts the running executable with args, without stdio, in its own
// session / process group so the user's Ctrl-C does not reach it, and does not
// wait for it.
func Detached(args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return start(exe, args...)
}

func start(exe string, args ...string) error {
	// Background: the child must outlive any cancellation of this command.
	cmd := exec.CommandContext(context.Background(), exe, args...) //nolint:gosec // G204: our own executable
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	cmd.SysProcAttr = detach()
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
