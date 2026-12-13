package cli

import (
	"context"
	"encoding/json"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/protocol"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

var eventsCmd = &command{
	name:    "events",
	args:    "[names...]",
	summary: "Stream events as JSON lines until interrupted (optionally only <names>)",
	help: `Prints one JSON object per event: {"eventType": ..., "eventData": ...}.
Names accept any spelling (CurrentProgramSceneChanged or current-program-scene-changed).
High-volume events (volume meters etc.) are not subscribed.

Examples:
  obs-cli events
  obs-cli events CurrentProgramSceneChanged InputMuteStateChanged
`,
	run: func(a *App, ctx context.Context, e *env, args []string) error {
		obs, _, err := a.Connector.Connect(ctx, a.layers(e), usecase.EventsAll)
		if err != nil {
			return err
		}
		defer obs.Close()
		want := map[string]bool{}
		var p *protocol.Protocol
		if len(args) > 0 { // only needed to accept any spelling of event names
			p, _ = a.Protocols.Load(ctx, obs.ServerVersion())
		}
		for _, n := range args {
			if ev, ok := p.Event(n); ok {
				n = ev.Type
			}
			want[n] = true
		}
		keep := func(t string) bool { return len(want) == 0 || want[t] }
		return usecase.StreamEvents(ctx, obs, keep, func(ev usecase.Event) error {
			data := ev.Data
			if len(data) == 0 {
				data = json.RawMessage("null")
			}
			return e.out.Line(map[string]any{"eventType": ev.Type, "eventData": data})
		})
	},
}
