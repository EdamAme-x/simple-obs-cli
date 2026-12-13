package cli

import (
	"context"
	"strings"
)

// command is a built-in command. Help text is generated from these fields.
type command struct {
	name                string
	args                string // usage after the name
	summary             string
	help                string // details and examples
	run                 func(a *App, ctx context.Context, e *env, args []string) error
	noNotice            bool // never show the update notice (e.g. while updating)
	ignoresConfigErrors bool // usable while the config file is broken
}

// commands in help order; each is defined in its cmd_*.go file.
var commands []*command

func init() {
	commands = []*command{statusCmd, sceneCmd, shotCmd, eventsCmd, callCmd, batchCmd, rawCmd, configCmd, updateCmd, versionCmd, helpCmd}
}

func lookupCommand(name string) *command {
	for _, c := range commands {
		if c.name == name {
			return c
		}
	}
	if name == updateCheckCmd.name { // hidden: not in help
		return updateCheckCmd
	}
	return nil
}

// usageOf is the command with its arguments, e.g. "scene [name]".
func usageOf(c *command) string { return strings.TrimSpace(c.name + " " + c.args) }
