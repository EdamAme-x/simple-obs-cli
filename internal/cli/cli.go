// Package cli implements the obs-cli command line.
package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/obs"
	"github.com/EdamAme-x/simple-obs-cli/internal/spec"
)

// App holds the process environment so commands can be tested in-process.
type App struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	Version        string
	HTTP           *http.Client
	// Executable returns the path of the binary to replace on update.
	Executable func() (string, error)
	// Platform is the update asset key, e.g. linux_amd64.
	Platform string
}

type globals struct {
	config, url, password, timeout, out string
	compact                             bool
}

// Main runs the CLI and returns the process exit code.
func (a *App) Main(ctx context.Context, args []string) int {
	if err := a.Run(ctx, args); err != nil {
		fmt.Fprintln(a.Stderr, "error:", err)
		var ue usageError
		if errors.As(err, &ue) {
			return 2
		}
		return 1
	}
	return 0
}

// usageError marks invalid command lines (exit code 2).
type usageError struct{ error }

func usagef(format string, a ...any) error { return usageError{fmt.Errorf(format, a...)} }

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
					return g, nil, usagef("%s needs a value", name)
				}
				i++
				val = args[i] //nolint:gosec // G602: bounds checked above
			}
			*p = val
			continue
		}
		rest = append(rest, a)
	}
	return g, rest, nil
}

// Run executes one command line.
func (a *App) Run(ctx context.Context, args []string) error {
	g, args, err := parseGlobals(args)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		fmt.Fprint(a.Stdout, usage())
		return nil
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "help", "-h", "--help":
		return a.cmdHelp(rest)
	case "version", "--version", "-v":
		fmt.Fprintln(a.Stdout, a.Version)
		return nil
	case "config":
		return a.cmdConfig(g, rest)
	case "update":
		return a.cmdUpdate(ctx, rest)
	case "events":
		return a.cmdEvents(ctx, g, rest)
	case "status":
		return a.withClient(ctx, g, func(ctx context.Context, c *obs.Client) error { return a.cmdStatus(ctx, g, c) })
	case "scene":
		return a.withClient(ctx, g, func(ctx context.Context, c *obs.Client) error { return a.cmdScene(ctx, g, c, rest) })
	case "shot":
		return a.withClient(ctx, g, func(ctx context.Context, c *obs.Client) error { return a.cmdShot(ctx, c, rest) })
	case "call":
		if len(rest) == 0 {
			return usagef("usage: obs-cli call <RequestType> [args]")
		}
		typ, r := rest[0], spec.FindRequest(rest[0])
		if r != nil {
			typ = r.Type
		}
		return a.request(ctx, g, typ, r, rest[1:])
	}
	if r := spec.FindRequest(cmd); r != nil {
		if len(rest) > 0 && (rest[0] == "-h" || rest[0] == "--help") {
			fmt.Fprint(a.Stdout, r.Detail())
			return nil
		}
		return a.request(ctx, g, r.Type, r, rest)
	}
	msg := fmt.Sprintf("unknown command %q", cmd)
	if s := spec.Suggest(cmd); len(s) > 0 {
		if len(s) > 8 {
			s = s[:8]
		}
		msg += "; did you mean: " + strings.Join(s, ", ")
	}
	return usagef("%s (see: obs-cli help)", msg)
}

func (a *App) connect(ctx context.Context, g globals, events uint32) (*obs.Client, *settings, error) {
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

func (a *App) withClient(ctx context.Context, g globals, fn func(context.Context, *obs.Client) error) error {
	c, s, err := a.connect(ctx, g, obs.EventsNone)
	if err != nil {
		return err
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(ctx, s.Timeout*6)
	defer cancel()
	return fn(ctx, c)
}

func (a *App) request(ctx context.Context, g globals, typ string, r *spec.Request, args []string) error {
	data, err := buildData(r, args, a.Stdin)
	if err != nil {
		return usageError{err}
	}
	return a.withClient(ctx, g, func(ctx context.Context, c *obs.Client) error {
		var d any
		if len(data) > 0 {
			d = data
		}
		res, err := c.Call(ctx, typ, d)
		if err != nil {
			return err
		}
		return a.output(g, res)
	})
}

// output prints JSON, or with -o writes it to a file (decoding imageData to an image).
func (a *App) output(g globals, res json.RawMessage) error {
	if len(res) == 0 || string(res) == "null" {
		return nil
	}
	if g.out != "" {
		var img struct {
			ImageData string `json:"imageData"`
		}
		if json.Unmarshal(res, &img) == nil && img.ImageData != "" {
			return a.writeImage(g.out, img.ImageData)
		}
		return os.WriteFile(g.out, res, 0o644)
	}
	var buf bytes.Buffer
	var err error
	if g.compact {
		err = json.Compact(&buf, res)
	} else {
		err = json.Indent(&buf, res, "", "  ")
	}
	if err != nil {
		return err
	}
	buf.WriteByte('\n')
	_, err = a.Stdout.Write(buf.Bytes())
	return err
}

func (a *App) writeImage(path, dataURI string) error {
	_, b64, ok := strings.Cut(dataURI, ",")
	if !ok {
		b64 = dataURI
	}
	b, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return fmt.Errorf("decode image: %w", err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	fmt.Fprintln(a.Stdout, abs)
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

func (a *App) printJSON(g globals, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return a.output(g, b)
}

func (a *App) cmdStatus(ctx context.Context, g globals, c *obs.Client) error {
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
	return a.printJSON(g, map[string]any{
		"obsVersion": ver.OBSVersion, "websocketVersion": c.OBSWebSocketVersion,
		"scene":     sc.Name,
		"streaming": st.Active, "streamTimecode": st.Timecode,
		"recording": rec.Active, "recordPaused": rec.Paused, "recordTimecode": rec.Timecode,
		"fps": stats["activeFps"], "cpuUsage": stats["cpuUsage"],
	})
}

func (a *App) cmdScene(ctx context.Context, g globals, c *obs.Client, args []string) error {
	if len(args) > 0 {
		return call(ctx, c, "SetCurrentProgramScene", map[string]any{"sceneName": strings.Join(args, " ")}, nil)
	}
	var l struct {
		Current string `json:"currentProgramSceneName"`
		Scenes  []struct {
			Name string `json:"sceneName"`
		} `json:"scenes"`
	}
	if err := call(ctx, c, "GetSceneList", nil, &l); err != nil {
		return err
	}
	names := make([]string, len(l.Scenes))
	for i, s := range l.Scenes { // OBS lists bottom-up; show in UI order
		names[len(l.Scenes)-1-i] = s.Name
	}
	return a.printJSON(g, map[string]any{"current": l.Current, "scenes": names})
}

func (a *App) cmdShot(ctx context.Context, c *obs.Client, args []string) error {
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
	return a.writeImage(file, img.ImageData)
}

func (a *App) cmdEvents(ctx context.Context, g globals, filter []string) error {
	c, _, err := a.connect(ctx, g, obs.EventsAll)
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
	enc := json.NewEncoder(a.Stdout)
	for {
		select {
		case <-ctx.Done():
			return nil
		case e, ok := <-c.Events:
			if !ok {
				return c.Err()
			}
			if len(want) == 0 || want[e.EventType] {
				if err := enc.Encode(map[string]any{"eventType": e.EventType, "eventData": e.EventData}); err != nil {
					return err
				}
			}
		}
	}
}

func (a *App) httpClient() *http.Client {
	if a.HTTP != nil {
		return a.HTTP
	}
	return &http.Client{Timeout: 5 * time.Minute}
}
