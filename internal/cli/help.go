package cli

import (
	"fmt"
	"strings"

	"github.com/EdamAme-x/simple-obs-cli/internal/spec"
)

const usageHead = `obs-cli - control OBS Studio over obs-websocket v5

Usage:
  obs-cli <request> [args]        run any obs-websocket request (list below)
  obs-cli status                  OBS version, scene, stream/record state
  obs-cli scene [name]            list scenes / switch scene
  obs-cli shot [file] [source]    save a screenshot (default: screenshot.png, current scene)
  obs-cli events [names...]       stream events as JSON lines
  obs-cli call <Type> [args]      raw request (vendor or newer requests)
  obs-cli config [init|path]      show resolved connection / create config file
  obs-cli update [--check]        update to the latest release
  obs-cli help [request|category|event|ai]

Args:  key=value (typed from the protocol)  key:=<json>  '{"k":"v"}'  -  (stdin JSON)
       bare values fill fields in order, e.g. obs-cli set-input-mute Mic true
Flags: --config FILE  --url ws://host:4455  --password PW  --timeout 5s  -o FILE  --compact
Env:   OBS_URL  OBS_PASSWORD  OBS_TIMEOUT  OBS_CLI_CONFIG
With no url/password set, they are read from OBS's own WebSocket settings on this machine.
`

func usage() string {
	var b strings.Builder
	b.WriteString(usageHead)
	b.WriteString("\nRequests (obs-cli help <name|category>):\n")
	for _, cat := range spec.Categories() {
		fmt.Fprintf(&b, "  %s:\n", cat)
		line := "   "
		for _, r := range spec.ByCategory(cat) {
			n := " " + spec.Kebab(r.Type)
			if len(line)+len(n) > 100 {
				b.WriteString(line + "\n")
				line = "   "
			}
			line += n
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

const aiHead = `# obs-cli reference (for AI agents)
obs-cli controls a running OBS Studio through obs-websocket v5. Connection is auto-detected.
Output is JSON on stdout; errors go to stderr with exit code 1.

- Call:     obs-cli <request> key=value ...   (request names are kebab-case or PascalCase)
- Typing:   key=value is converted by the field type; use key:=<json> for objects/arrays,
            dotted keys for nested fields (keyModifiers.shift=true)
- Details:  obs-cli help <request>   full field docs and defaults
- Shortcuts: status | scene [name] | shot [file] [source] | events [names...]
- Images:   add -o out.png to any request returning imageData to save it as a file
- Errors:   "code 600" = resource not found, check names with get-scene-list / get-input-list
`

func (a *App) cmdHelp(args []string) error {
	if len(args) == 0 {
		fmt.Fprint(a.Stdout, usage())
		return nil
	}
	q := strings.Join(args, " ")
	switch strings.ToLower(q) {
	case "ai", "--ai", "llm":
		fmt.Fprint(a.Stdout, aiHead+"\n"+spec.Reference())
		return nil
	case "events":
		for _, e := range spec.Events {
			fmt.Fprintf(a.Stdout, "%-36s %s\n", e.Type, strings.SplitN(e.Desc, "\n", 2)[0])
		}
		return nil
	}
	if r := spec.FindRequest(q); r != nil {
		fmt.Fprint(a.Stdout, r.Detail())
		return nil
	}
	if e := spec.FindEvent(q); e != nil {
		fmt.Fprint(a.Stdout, e.Detail())
		return nil
	}
	if rs := spec.ByCategory(q); len(rs) > 0 {
		for _, r := range rs {
			fmt.Fprintln(a.Stdout, r.Signature())
		}
		return nil
	}
	if s := spec.Suggest(q); len(s) > 0 {
		fmt.Fprintln(a.Stdout, strings.Join(s, "\n"))
		return nil
	}
	return usagef("no help for %q", q)
}
