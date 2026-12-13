package cli

import (
	"strings"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/connection"
	"github.com/EdamAme-x/simple-obs-cli/internal/infra/configfile"
)

// Options are the global flags; they are accepted anywhere before "--".
type Options struct {
	Config, URL, Password, Timeout, Out string
	Compact, JSON, NoUpdateNotice, Help bool
	// Literal is how many trailing arguments came after "--" (-1: none).
	// Request arguments there are never read as --key flags.
	Literal int
}

type flagSpec struct {
	names []string
	value bool // takes a value
	usage string
	set   func(o *Options, v string)
}

// flagSpecs is the single source for parsing and for help output.
var flagSpecs = []flagSpec{
	{[]string{"--url"}, true, "obs-websocket URL (default: from OBS's settings, else ws://127.0.0.1:4455)", func(o *Options, v string) { o.URL = v }},
	{[]string{"--password"}, true, "obs-websocket password (default: from OBS's settings for local connections)", func(o *Options, v string) { o.Password = v }},
	{[]string{"--timeout"}, true, "connect/request timeout, e.g. 5s or 500ms (default 5s)", func(o *Options, v string) { o.Timeout = v }},
	{[]string{"--config"}, true, "config file (default: {config})", func(o *Options, v string) { o.Config = v }},
	{[]string{"-o", "--out"}, true, "write the response to a file; image data is decoded (e.g. -o shot.png)", func(o *Options, v string) { o.Out = v }},
	{[]string{"--compact"}, false, "print JSON on one line", func(o *Options, _ string) { o.Compact = true }},
	{[]string{"--json"}, false, "JSON-only output: results on stdout, errors and notices as JSON on stderr", func(o *Options, _ string) { o.JSON = true }},
	{[]string{"--no-update-notice"}, false, "do not check for or print the new-version notice", func(o *Options, _ string) { o.NoUpdateNotice = true }},
	{[]string{"-h", "--help"}, false, "show help for the command", func(o *Options, _ string) { o.Help = true }},
}

// flagUsage renders a flag's usage with run-time defaults filled in.
func flagUsage(f flagSpec) string {
	return strings.ReplaceAll(f.usage, "{config}", configfile.DefaultPath())
}

func findFlag(name string) *flagSpec {
	for i, f := range flagSpecs {
		for _, n := range f.names {
			if n == name {
				return &flagSpecs[i]
			}
		}
	}
	return nil
}

// ParseOptions extracts global flags and returns the remaining arguments.
func ParseOptions(args []string) (Options, []string, error) {
	o := Options{Literal: -1}
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			o.Literal = len(args) - i - 1
			return o, append(rest, args[i+1:]...), nil
		}
		name, val, hasVal := strings.Cut(a, "=")
		f := findFlag(name)
		if f == nil || !strings.HasPrefix(a, "-") {
			rest = append(rest, a)
			continue
		}
		switch {
		case f.value && !hasVal:
			if i+1 >= len(args) {
				return o, nil, usagef("%s needs a value", name)
			}
			i++
			val = args[i] //nolint:gosec // G602: bounds checked above
		case !f.value && hasVal:
			return o, nil, usagef("%s takes no value", name)
		}
		f.set(&o, val)
	}
	return o, rest, nil
}

// layers returns connection settings in priority order: flags, env, config file.
func (a *App) layers(e *env) []connection.NamedLayer {
	return []connection.NamedLayer{
		{Name: "flag", Layer: connection.Layer{URL: e.opts.URL, Password: e.opts.Password, Timeout: e.opts.Timeout}},
		{Name: "env", Layer: connection.Layer{URL: a.getenv("OBS_URL"), Password: a.getenv("OBS_PASSWORD"), Timeout: a.getenv("OBS_TIMEOUT")}},
		{Name: "config file", Layer: connection.Layer{URL: e.cfg.URL, Password: e.cfg.Password, Timeout: e.cfg.Timeout}},
	}
}
