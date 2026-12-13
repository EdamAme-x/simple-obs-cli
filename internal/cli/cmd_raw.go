package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

var rawCmd = &command{
	name:    "raw",
	args:    "<message|op data|->",
	summary: "Send one obs-websocket message as is and print the reply as is",
	help: `The lowest level: obs-cli connects and identifies, then writes your message
unchanged and prints the server's reply message ({"op": ..., "d": ...}).

  op 6 Request / 8 RequestBatch   prints the op 7 / op 9 reply (requestId is added if missing)
  op 3 Reidentify                 prints the op 2 Identified reply
  other ops                       are written; nothing is printed

The message is a JSON object, "<op> <d>", or - for stdin.
Exits 4 when OBS reports a failed request (the reply is still printed).

Examples:
  obs-cli raw '{"op":6,"d":{"requestType":"GetVersion"}}'
  obs-cli raw 8 '{"requests":[{"requestType":"GetVersion"},{"requestType":"GetStats"}]}'
  obs-cli raw 3 '{"eventSubscriptions":65536}'
`,
	run: func(a *App, ctx context.Context, e *env, args []string) error {
		msg, err := rawMessage(args, a.Stdin)
		if err != nil {
			return usageError{err}
		}
		obs, _, err := a.Connector.Connect(ctx, a.layers(e), usecase.EventsNone)
		if err != nil {
			return err
		}
		defer obs.Close()
		reply, err := obs.Send(ctx, msg)
		if err != nil {
			return err
		}
		if reply == nil {
			return nil
		}
		if err := e.out.Raw(reply); err != nil {
			return err
		}
		return rawFailure(reply)
	},
}

// rawMessage builds the message from '{...}', "<op> <d>" or - (stdin).
func rawMessage(args []string, stdin io.Reader) (json.RawMessage, error) {
	switch {
	case len(args) == 1 && args[0] == "-":
		if stdin == nil {
			return nil, fmt.Errorf("no stdin")
		}
		b, err := io.ReadAll(stdin)
		if err != nil {
			return nil, err
		}
		return rawMessage([]string{string(b)}, nil)
	case len(args) == 1:
		var m struct {
			Op *int `json:"op"`
		}
		if err := json.Unmarshal([]byte(args[0]), &m); err != nil || m.Op == nil {
			return nil, fmt.Errorf(`invalid message: want {"op": <number>, "d": {...}}`)
		}
		return json.RawMessage(strings.TrimSpace(args[0])), nil
	case len(args) == 2:
		op, err := strconv.Atoi(args[0])
		if err != nil {
			return nil, fmt.Errorf("op must be a number, got %q", args[0])
		}
		if !json.Valid([]byte(args[1])) {
			return nil, fmt.Errorf("d is not valid JSON")
		}
		return json.RawMessage(fmt.Sprintf(`{"op":%d,"d":%s}`, op, args[1])), nil
	default:
		return nil, fmt.Errorf("usage: obs-cli raw '<message>' | obs-cli raw <op> '<d>' | obs-cli raw -")
	}
}

// rawFailure turns a failed request status in a reply into an exit code 4.
func rawFailure(reply json.RawMessage) error {
	var m struct {
		Op int `json:"op"`
		D  struct {
			usecase.BatchResult
			Results []usecase.BatchResult `json:"results"`
		} `json:"d"`
	}
	if err := json.Unmarshal(reply, &m); err != nil {
		return nil //nolint:nilerr // not a request reply: nothing failed
	}
	switch m.Op {
	case 7:
		if !m.D.RequestStatus.Result {
			return &usecase.BatchFailure{Result: m.D.BatchResult}
		}
	case 9:
		for i, r := range m.D.Results {
			if !r.RequestStatus.Result {
				return &usecase.BatchFailure{Index: i, Result: r}
			}
		}
	}
	return nil
}
