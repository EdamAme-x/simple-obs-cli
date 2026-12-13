package cli

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/protocol"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

var helpCmd = &command{
	name:    "help",
	args:    "[topic]",
	summary: "Help for a command, request, category or event (also: requests, events, ai)",
	help: `Topics:
  obs-cli help                 this overview
  obs-cli help <command>       a built-in command (status, scene, ...)
  obs-cli help <request>       arguments and results of a request (get-scene-list, ...)
  obs-cli help <category>      requests of a category (scenes, inputs, ...)
  obs-cli help <event>         an event's data
  obs-cli help requests        every request with its arguments
  obs-cli help events          every event
  obs-cli help ai              compact reference for AI agents
Add --json for machine-readable help.
`,
	ignoresConfigErrors: true,
	run: func(a *App, ctx context.Context, e *env, args []string) error {
		if len(args) == 0 {
			return a.printUsage(ctx, e)
		}
		return a.helpTopic(ctx, e, args)
	},
}

// helpProtocol loads the description for the last OBS seen (or the latest).
func (a *App) helpProtocol(ctx context.Context) (*protocol.Protocol, usecase.ProtocolInfo) {
	si, _ := a.Protocols.LastServer()
	return a.Protocols.Load(ctx, si.WebSocketVersion)
}

func (a *App) printCommandHelp(e *env, c *command) error {
	return e.out.Text(commandHelpText(c), map[string]any{"command": c.name, "usage": "obs-cli " + usageOf(c), "summary": c.summary, "help": c.help})
}

func commandHelpText(c *command) string {
	text := fmt.Sprintf("Usage: obs-cli %s\n\n%s\n", usageOf(c), c.summary)
	if c.help != "" {
		text += "\n" + c.help
	}
	return text + "\nGlobal flags: see obs-cli help\n"
}

func (a *App) helpTopic(ctx context.Context, e *env, args []string) error {
	q := strings.Join(args, " ")
	if c := lookupCommand(q); c != nil && c != eventsCmd {
		return a.printCommandHelp(e, c)
	}
	p, info := a.helpProtocol(ctx)
	switch strings.ToLower(q) {
	case "ai", "llm", "agent", "agents":
		return e.out.Text(a.aiReference(p, info), a.usageJSON(p, info, true))
	case "requests":
		var b strings.Builder
		var all []map[string]any
		for _, cat := range p.Categories() {
			fmt.Fprintf(&b, "%s:\n%s\n", cat, signatures(p, cat))
			for _, r := range p.ByCategory(cat) {
				all = append(all, requestJSON(&r))
			}
		}
		if p == nil {
			b.WriteString(protocolUnavailable(info))
		}
		return e.out.Text(b.String(), map[string]any{"protocol": protocolJSON(info), "requests": all})
	case "events": // the command's help followed by every event
		var b strings.Builder
		b.WriteString(commandHelpText(eventsCmd) + "\nEvents:\n")
		var evs []protocol.Event
		if p != nil {
			evs = p.Events
		} else {
			b.WriteString(protocolUnavailable(info))
		}
		for _, ev := range evs {
			fmt.Fprintf(&b, "  %-40s %s\n", ev.Type, firstLine(ev.Description))
		}
		return e.out.Text(b.String(), map[string]any{"command": "events", "usage": "obs-cli " + usageOf(eventsCmd), "protocol": protocolJSON(info), "events": evs})
	}
	if r, ok := p.Request(q); ok {
		return e.out.Text(requestDetail(r), requestJSON(r))
	}
	if ev, ok := p.Event(q); ok {
		return e.out.Text(eventDetail(ev), ev)
	}
	if rs := p.ByCategory(q); len(rs) > 0 {
		var names []map[string]any
		for _, r := range rs {
			names = append(names, requestJSON(&r))
		}
		return e.out.Text(signatures(p, q), map[string]any{"category": q, "requests": names})
	}
	msg := fmt.Sprintf("no help for %q", q)
	if s := suggestions(p, q); s != "" {
		msg += "; did you mean: " + s
	}
	if p == nil {
		msg += " (" + strings.TrimSpace(protocolUnavailable(info)) + ")"
	}
	return usagef("%s", msg)
}

func protocolJSON(info usecase.ProtocolInfo) map[string]any {
	m := map[string]any{"version": info.Version, "origin": info.Origin}
	if info.Err != nil {
		m["error"] = info.Err.Error()
	}
	return m
}

func protocolUnavailable(info usecase.ProtocolInfo) string {
	reason := "unknown error"
	if info.Err != nil {
		reason = info.Err.Error()
	}
	return "The request list is unavailable (" + reason + ").\n" +
		"Requests still work by name (obs-cli get-version); the list is cached after OBS or the network is reachable.\n"
}

// envVars documents the environment variables (also used by --json help).
var envVars = [][2]string{
	{"OBS_URL, OBS_PASSWORD, OBS_TIMEOUT", "connection settings, like --url/--password/--timeout"},
	{"OBS_CLI_CONFIG", "config file path, like --config"},
	{"OBS_CLI_JSON=1", "JSON-only output, like --json"},
	{"OBS_CLI_NO_UPDATE_NOTICE=1", "no update check or notice, like --no-update-notice"},
	{"OBS_CLI_CACHE_DIR", "where the protocol and update state are cached"},
	{"OBS_CLI_PROTOCOL_URL", "protocol.json URL template; {ref} is the obs-websocket version or master"},
	{"OBS_CLI_DIST_URL", "release manifest location for update (internal mirrors)"},
}

var exitCodes = [][2]string{
	{"0", "success"}, {"1", "error"}, {"2", "invalid command line"},
	{"3", "cannot connect to OBS"}, {"4", "OBS rejected the request"},
}

func (a *App) printUsage(ctx context.Context, e *env) error {
	p, info := a.helpProtocol(ctx)
	var b strings.Builder
	fmt.Fprintf(&b, "obs-cli %s - Simple CLI for OBS Studio (obs-websocket v5)\n\n", a.Version)
	b.WriteString("Usage:\n  obs-cli <command> [args] [flags]\n  obs-cli <request> [args] [flags]   any obs-websocket request, e.g. obs-cli get-scene-list\n\n")
	b.WriteString("Commands:\n")
	width := 0
	for _, c := range commands {
		width = max(width, len(usageOf(c)))
	}
	for _, c := range commands {
		fmt.Fprintf(&b, "  %-*s  %s\n", width, usageOf(c), c.summary)
	}
	b.WriteString(`
Requests:
  Every obs-websocket request is a command in kebab-case (GetSceneList -> get-scene-list).
    key=value     value typed by the protocol (number, boolean, object)
    --key value   the same; --scene-name X, --sceneName=X ("--" ends these flags)
    key:=json     raw JSON value               a.b=value   nested field
    '{"k":"v"}'   JSON object                  -           JSON object from stdin
    value         fills the request's fields in order: obs-cli set-input-mute Mic true
  Nested settings (inputSettings.font.size=96) keep their sibling values; overlay=false replaces.
  Requests obs-cli does not know are sent to OBS unchanged, so new OBS features work at once.
  The protocol description matching the connected OBS is downloaded once and cached.

Flags:
`)
	for _, f := range flagSpecs {
		name := strings.Join(f.names, ", ")
		if f.value {
			name += " " + strings.ToUpper(strings.TrimLeft(f.names[len(f.names)-1], "-"))
		}
		fmt.Fprintf(&b, "  %-24s %s\n", name, flagUsage(f))
	}
	b.WriteString("\nEnvironment:\n")
	for _, v := range envVars {
		fmt.Fprintf(&b, "  %-36s %s\n", v[0], v[1])
	}
	codes := make([]string, len(exitCodes))
	for i, c := range exitCodes {
		codes[i] = c[0] + " " + c[1]
	}
	b.WriteString("\nOutput:\n  Results are JSON on stdout. Errors and notices go to stderr (as JSON lines with --json).\n")
	b.WriteString("  Exit codes: " + strings.Join(codes, ", ") + "\n")
	b.WriteString(`
Shortcuts:
  Make your own by putting obs-cli commands in a script, then bind it to a hotkey,
  a Stream Deck button or a launcher:
    intro.sh    obs-cli scene Intro && obs-cli set-input-mute Mic false && obs-cli start-record
    intro.bat   (the same line; cmd.exe and PowerShell 7 understand && too)
  Steps OBS should run back to back in one round trip go in a batch file, one per line:
    obs-cli batch --execution-type serial-frame @intro.txt
  In scripts, use --json and the exit codes to decide what to do next.
`)
	fmt.Fprintf(&b, "\nRequests (protocol %s, %s):  obs-cli help <request|category>\n", info.Version, info.Origin)
	if p != nil {
		b.WriteString(requestList(p, 100))
	} else {
		b.WriteString("  " + strings.ReplaceAll(strings.TrimSpace(protocolUnavailable(info)), "\n", "\n  ") + "\n")
	}
	b.WriteString(`
Examples:
  obs-cli status
  obs-cli scene "Scene 2"
  obs-cli set-input-volume inputName=Mic inputVolumeDb=-10
  obs-cli toggle-record
  obs-cli shot out.png
  obs-cli events CurrentProgramSceneChanged
  obs-cli help get-scene-list
  obs-cli help ai

Setup: in OBS, enable Tools > WebSocket Server Settings > Enable WebSocket server.
Settings: "obs-cli config" shows them. For temporary settings run "obs-cli config temp"
  (creates a new file under ` + os.TempDir() + `), edit it, and pass --config <file>.
`)
	return e.out.Text(b.String(), a.usageJSON(p, info, false))
}

func (a *App) usageJSON(p *protocol.Protocol, info usecase.ProtocolInfo, full bool) map[string]any {
	var cmds, flags, env []map[string]any
	for _, c := range commands {
		cmds = append(cmds, map[string]any{"name": c.name, "usage": "obs-cli " + usageOf(c), "summary": c.summary})
	}
	for _, f := range flagSpecs {
		flags = append(flags, map[string]any{"names": f.names, "takesValue": f.value, "usage": flagUsage(f)})
	}
	for _, v := range envVars {
		env = append(env, map[string]any{"name": v[0], "usage": v[1]})
	}
	codes := map[string]string{}
	for _, c := range exitCodes {
		codes[c[0]] = c[1]
	}
	var reqs []map[string]any
	if p != nil {
		for _, r := range p.Requests {
			if full {
				reqs = append(reqs, requestJSON(&r))
			} else {
				reqs = append(reqs, map[string]any{"name": protocol.Kebab(r.Type), "requestType": r.Type, "category": r.Category, "summary": firstLine(r.Description)})
			}
		}
		sort.SliceStable(reqs, func(i, j int) bool { return reqs[i]["category"].(string) < reqs[j]["category"].(string) })
	}
	return map[string]any{
		"name": "obs-cli", "version": a.Version, "commands": cmds, "flags": flags, "env": env,
		"exitCodes": codes, "protocol": protocolJSON(info), "requests": reqs,
		"updateCommand": UpdateCommand,
	}
}

func (a *App) aiReference(p *protocol.Protocol, info usecase.ProtocolInfo) string {
	var b strings.Builder
	b.WriteString(`# obs-cli reference for AI agents
obs-cli controls a running OBS Studio over obs-websocket v5. The connection is auto-detected.

Rules:
- Run: obs-cli <request> key=value ...   (kebab-case or PascalCase names)
  --key value / --key=value also work (--scene-name X); a boolean flag alone means true.
- Nested settings: inputSettings.font.size=96 changes only that value (obs-cli merges it into the
  current settings); add overlay=false to replace the whole settings object.
- Use --json for machine-readable output: one JSON document on stdout; errors and notices
  are JSON lines on stderr ({"error": {...}}, {"notice": {...}}).
- Exit codes: 0 ok, 1 error, 2 usage error, 3 cannot connect to OBS, 4 OBS rejected the request.
- Types: key=value is converted by the field type; key:=<json> for objects/arrays;
  dotted keys for nested fields (keyModifiers.shift=true); '{...}' or - (stdin) for whole objects.
- Details for one request: obs-cli help <request> [--json]
- Shortcuts: status | scene [name] | shot [file] [source] | events [names...]
- Reusable shortcuts: write the obs-cli commands into a .sh / .bat / .ps1 script (or a file for
  obs-cli batch @file) instead of retyping them; check exit codes between steps.
- Several requests in one round trip: obs-cli batch "req args" "req args" (or - / @file, one per
  line; JSON also works); --halt-on-failure, --execution-type serial-frame|parallel; Sleep works in batches.
- Lowest level: obs-cli raw '{"op":6,"d":{...}}' sends any obs-websocket message and prints the reply.
- High-volume events (InputVolumeMeters ...) are subscribed when named: obs-cli events InputVolumeMeters
- Images: add -o out.png to a request that returns imageData to save the decoded image.
- Unknown request names are passed to OBS unchanged.
- Connection settings: never edit the user's config file. Run "obs-cli config temp", edit the
  printed file, then add --config <file> to every command (or set OBS_CLI_CONFIG=<file>).
- If stderr shows an update notice, run "obs-cli update" first, then continue.

`)
	fmt.Fprintf(&b, "## Requests (protocol %s; name arg:type, ? = optional, -> response)\n", info.Version)
	if p == nil {
		b.WriteString(protocolUnavailable(info))
		return b.String()
	}
	for _, cat := range p.Categories() {
		fmt.Fprintf(&b, "\n### %s\n%s", cat, signatures(p, cat))
	}
	b.WriteString("\n## Events (obs-cli events [names...])\n")
	names := make([]string, len(p.Events))
	for i, ev := range p.Events {
		names[i] = ev.Type
	}
	b.WriteString(strings.Join(names, ", ") + "\n")
	return b.String()
}
