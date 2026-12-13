// obs-cli: control OBS Studio over obs-websocket v5, from the shell or as an MCP server.
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/EdamAme-x/obs-mcp/internal/obs"
	"github.com/EdamAme-x/obs-mcp/internal/spec"
)

var version = "dev" // set by -ldflags "-X main.version=..."

type globals struct {
	config, url, password, timeout, out string
	compact                             bool
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// parseGlobals pulls known flags from anywhere in args; "--" stops flag parsing.
func parseGlobals(args []string) (globals, []string, error) {
	var g globals
	var rest []string
	vals := map[string]*string{"--config": &g.config, "--url": &g.url, "--password": &g.password, "--timeout": &g.timeout, "-o": &g.out, "--out": &g.out}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			rest = append(rest, args[i+1:]...)
			break
		}
		if a == "--compact" {
			g.compact = true
			continue
		}
		name, val, hasVal := strings.Cut(a, "=")
		if p, ok := vals[name]; ok {
			if !hasVal {
				if i+1 >= len(args) {
					return g, nil, fmt.Errorf("%s needs a value", name)
				}
				i++
				val = args[i]
			}
			*p = val
			continue
		}
		rest = append(rest, a)
	}
	return g, rest, nil
}

func run(args []string) error {
	g, args, err := parseGlobals(args)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		fmt.Print(usage())
		return nil
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "help", "-h", "--help":
		return cmdHelp(rest)
	case "version", "--version", "-v":
		fmt.Println(getVersion())
		return nil
	case "config":
		return cmdConfig(g, rest)
	case "mcp":
		return cmdMCP(g)
	case "events":
		return cmdEvents(g, rest)
	case "status":
		return withClient(g, func(ctx context.Context, c *obs.Client) error { return cmdStatus(ctx, g, c) })
	case "scene":
		return withClient(g, func(ctx context.Context, c *obs.Client) error { return cmdScene(ctx, g, c, rest) })
	case "shot":
		return withClient(g, func(ctx context.Context, c *obs.Client) error { return cmdShot(ctx, g, c, rest) })
	case "call":
		if len(rest) == 0 {
			return errors.New("usage: obs-cli call <RequestType> [args]")
		}
		return request(g, rest[0], spec.FindRequest(rest[0]), rest[1:])
	}
	if r := spec.FindRequest(cmd); r != nil {
		if len(rest) > 0 && (rest[0] == "-h" || rest[0] == "--help") {
			fmt.Print(r.Detail())
			return nil
		}
		return request(g, r.Type, r, rest)
	}
	msg := fmt.Sprintf("unknown command %q", cmd)
	if s := spec.Suggest(cmd); len(s) > 0 {
		if len(s) > 8 {
			s = s[:8]
		}
		msg += "; did you mean: " + strings.Join(s, ", ")
	}
	return errors.New(msg + " (obs-cli help)")
}

func getVersion() string {
	if version == "dev" {
		if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			return bi.Main.Version
		}
	}
	return version
}

func connect(ctx context.Context, g globals, events uint32) (*obs.Client, *settings, error) {
	s, err := resolve(g)
	if err != nil {
		return nil, nil, err
	}
	dctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	c, err := obs.Dial(dctx, s.URL, s.Password, events)
	if err != nil {
		hint := ""
		if s.Local != nil && !s.Local.ServerEnabled {
			hint = "\nhint: enable it in OBS: Tools > WebSocket Server Settings > Enable WebSocket server"
		} else if s.Local == nil && isLoopback(s.URL) {
			hint = "\nhint: is OBS running with the WebSocket server enabled (Tools > WebSocket Server Settings)?"
		}
		return nil, s, fmt.Errorf("%w%s", err, hint)
	}
	return c, s, nil
}

func withClient(g globals, fn func(context.Context, *obs.Client) error) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	c, s, err := connect(ctx, g, obs.EventsNone)
	if err != nil {
		return err
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(ctx, s.Timeout*6)
	defer cancel()
	return fn(ctx, c)
}

func request(g globals, typ string, r *spec.Request, args []string) error {
	data, err := buildData(r, args)
	if err != nil {
		return err
	}
	return withClient(g, func(ctx context.Context, c *obs.Client) error {
		var d any
		if len(data) > 0 {
			d = data
		}
		res, err := c.Call(ctx, typ, d)
		if err != nil {
			return err
		}
		return output(g, res)
	})
}

// output prints JSON, or with -o writes it to a file (decoding imageData to an image).
func output(g globals, res json.RawMessage) error {
	if len(res) == 0 || string(res) == "null" {
		return nil
	}
	if g.out != "" {
		var img struct {
			ImageData string `json:"imageData"`
		}
		if json.Unmarshal(res, &img) == nil && img.ImageData != "" {
			return writeImage(g.out, img.ImageData)
		}
		return os.WriteFile(g.out, res, 0o644)
	}
	var buf bytes.Buffer
	if g.compact {
		json.Compact(&buf, res)
	} else {
		json.Indent(&buf, res, "", "  ")
	}
	buf.WriteByte('\n')
	_, err := os.Stdout.Write(buf.Bytes())
	return err
}

func writeImage(path, dataURI string) error {
	_, b64, ok := strings.Cut(dataURI, ",")
	if !ok {
		b64 = dataURI
	}
	b, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return err
	}
	abs, _ := filepath.Abs(path)
	fmt.Println(abs)
	return nil
}

func call(ctx context.Context, c *obs.Client, typ string, data any, v any) error {
	res, err := c.Call(ctx, typ, data)
	if err != nil {
		return err
	}
	if v != nil {
		return json.Unmarshal(res, v)
	}
	return nil
}

func printJSON(g globals, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return output(g, b)
}

func cmdStatus(ctx context.Context, g globals, c *obs.Client) error {
	var ver struct {
		OBSVersion string `json:"obsVersion"`
	}
	var sc struct {
		Name string `json:"sceneName"`
	}
	var st, rec struct {
		Active   bool   `json:"outputActive"`
		Paused   bool   `json:"outputPaused"`
		Timecode string `json:"outputTimecode"`
	}
	var stats map[string]any
	for _, x := range []struct {
		t string
		v any
	}{{"GetVersion", &ver}, {"GetCurrentProgramScene", &sc}, {"GetStreamStatus", &st}, {"GetRecordStatus", &rec}, {"GetStats", &stats}} {
		if err := call(ctx, c, x.t, nil, x.v); err != nil {
			return err
		}
	}
	return printJSON(g, map[string]any{
		"obsVersion": ver.OBSVersion, "websocketVersion": c.OBSWebSocketVersion,
		"scene":     sc.Name,
		"streaming": st.Active, "streamTimecode": st.Timecode,
		"recording": rec.Active, "recordPaused": rec.Paused, "recordTimecode": rec.Timecode,
		"fps": stats["activeFps"], "cpuUsage": stats["cpuUsage"],
	})
}

func cmdScene(ctx context.Context, g globals, c *obs.Client, args []string) error {
	if len(args) > 0 {
		return call(ctx, c, "SetCurrentProgramScene", map[string]any{"sceneName": strings.Join(args, " ")}, nil)
	}
	var l struct {
		Current string `json:"currentProgramSceneName"`
		Scenes  []struct {
			Name  string `json:"sceneName"`
			Index int    `json:"sceneIndex"`
		} `json:"scenes"`
	}
	if err := call(ctx, c, "GetSceneList", nil, &l); err != nil {
		return err
	}
	names := make([]string, len(l.Scenes))
	for i, s := range l.Scenes { // OBS lists bottom-up; show in UI order
		names[len(l.Scenes)-1-i] = s.Name
	}
	return printJSON(g, map[string]any{"current": l.Current, "scenes": names})
}

func cmdShot(ctx context.Context, g globals, c *obs.Client, args []string) error {
	file := "screenshot.png"
	if len(args) > 0 {
		file = args[0]
	}
	src := strings.Join(args[min(1, len(args)):], " ")
	if src == "" {
		var sc struct {
			Name string `json:"sceneName"`
		}
		if err := call(ctx, c, "GetCurrentProgramScene", nil, &sc); err != nil {
			return err
		}
		src = sc.Name
	}
	format := strings.TrimPrefix(strings.ToLower(filepath.Ext(file)), ".")
	if format == "" {
		format = "png"
	}
	var img struct {
		ImageData string `json:"imageData"`
	}
	if err := call(ctx, c, "GetSourceScreenshot", map[string]any{"sourceName": src, "imageFormat": format}, &img); err != nil {
		return err
	}
	return writeImage(file, img.ImageData)
}

func cmdEvents(g globals, filter []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	c, _, err := connect(ctx, g, obs.EventsAll)
	if err != nil {
		return err
	}
	defer c.Close()
	want := map[string]bool{}
	for _, f := range filter {
		if e := spec.FindEvent(f); e != nil {
			want[e.Type] = true
		} else {
			want[f] = true
		}
	}
	enc := json.NewEncoder(os.Stdout)
	for {
		select {
		case <-ctx.Done():
			return nil
		case e, ok := <-c.Events:
			if !ok {
				return c.Err()
			}
			if len(want) == 0 || want[e.EventType] {
				enc.Encode(map[string]any{"eventType": e.EventType, "eventData": e.EventData})
			}
		}
	}
}
