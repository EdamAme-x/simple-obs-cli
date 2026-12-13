package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/protocol"
	"github.com/EdamAme-x/simple-obs-cli/internal/infra/obsws"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

var callCmd = &command{
	name:    "call",
	args:    "<RequestType> [args]",
	summary: "Send a request by its exact name (vendor, new or unlisted requests)",
	help: `Sends <RequestType> exactly as written; arguments work as for any request.
Use it for requests obs-cli has no description for. Any request name also works
as a command directly (obs-cli get-version = obs-cli call GetVersion).

Examples:
  obs-cli call GetVersion
  obs-cli call CallVendorRequest vendorName=my-plugin requestType=ping
`,
	run: func(a *App, ctx context.Context, e *env, args []string) error {
		if len(args) == 0 {
			return usagef("usage: obs-cli call <RequestType> [args]")
		}
		return a.runRequest(ctx, e, args[0], args[1:], true)
	},
}

// runRequest sends one obs-websocket request. With exact, name is sent
// verbatim when the protocol description does not know it.
func (a *App) runRequest(ctx context.Context, e *env, name string, args []string, exact bool) error {
	needSpec := len(args) > 0 // arguments are typed by the description
	sess, ctx, done, err := a.session(ctx, e, needSpec)
	if err != nil {
		return err
	}
	defer done()
	req := sess.Resolve(name, needSpec)
	if exact && req.Spec == nil {
		req.Type = name
	}
	data, err := BuildData(req.Spec, withLiteral(args, e.opts.Literal), a.Stdin)
	if err != nil {
		return usageError{err}
	}
	if len(data) == 0 {
		data = nil
	}
	usecase.MergeNestedSettings(ctx, sess.OBS, sess.Protocol(), req.Spec, data)
	res, err := sess.OBS.Call(ctx, req.Type, data)
	if err != nil {
		return explainRequestError(err, sess, name)
	}
	if e.opts.Out != "" {
		return a.writeOut(e, res)
	}
	return e.out.Raw(res)
}

// explainRequestError adds suggestions when OBS does not know the request.
func explainRequestError(err error, sess *usecase.Session, name string) error {
	var re *obsws.RequestError
	if !errors.As(err, &re) || re.Code != 204 { // 204 = UnknownRequestType
		return err
	}
	msg := "unknown command or request " + `"` + name + `"`
	if s := suggestions(sess.Protocol(), name); s != "" {
		msg += "; did you mean: " + s
	}
	return usageError{errors.New(msg + " (see: obs-cli help)")}
}

func suggestions(p *protocol.Protocol, name string) string {
	var out []string
	for _, c := range commands {
		if len(name) > 2 && (strings.HasPrefix(c.name, name) || strings.HasPrefix(name, c.name)) {
			out = append(out, c.name)
		}
	}
	out = append(out, p.Suggest(name, 5)...)
	return strings.Join(out, ", ")
}

// writeOut saves a response to -o: decoded image data, else the JSON.
func (a *App) writeOut(e *env, res []byte) error {
	var img struct{ ImageData string }
	data := res
	if json.Unmarshal(res, &img) == nil && img.ImageData != "" {
		b, err := usecase.DecodeImage(img.ImageData)
		if err != nil {
			return err
		}
		data = b
	}
	if err := os.WriteFile(e.opts.Out, data, 0o644); err != nil {
		return err
	}
	abs, err := filepath.Abs(e.opts.Out)
	if err != nil {
		abs = e.opts.Out
	}
	return e.out.Message(abs, map[string]any{"path": abs, "bytes": len(data)})
}

// withLiteral puts back the "--" that ended flag parsing, so that BuildData
// reads the arguments after it as plain values.
func withLiteral(args []string, literal int) []string {
	if literal < 0 {
		return args
	}
	at := max(len(args)-literal, 0)
	out := make([]string, 0, len(args)+1)
	return append(append(append(out, args[:at]...), "--"), args[at:]...)
}
