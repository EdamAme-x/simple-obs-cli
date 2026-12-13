package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/protocol"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

var eventsCmd = &command{
	name:    "events",
	args:    "[names...] [--subscriptions S]",
	summary: "Stream events as JSON lines until interrupted (optionally only <names>)",
	help: `Prints one JSON object per event: {"eventType": ..., "eventData": ...}.
Names accept any spelling (CurrentProgramSceneChanged or current-program-scene-changed).
High-volume events (InputVolumeMeters, InputActiveStateChanged, InputShowStateChanged,
SceneItemTransformChanged) are subscribed when you name them.

  --subscriptions S   the exact EventSubscription mask: a number, or names joined
                      with commas (all,input-volume-meters), from the protocol description

Examples:
  obs-cli events
  obs-cli events CurrentProgramSceneChanged InputMuteStateChanged
  obs-cli events InputVolumeMeters
  obs-cli events --subscriptions all,scene-item-transform-changed
`,
	run: func(a *App, ctx context.Context, e *env, args []string) error {
		subs, names, err := eventsFlags(args)
		if err != nil {
			return err
		}
		obs, _, err := a.Connector.Connect(ctx, a.layers(e), usecase.EventsAll)
		if err != nil {
			return err
		}
		defer obs.Close()
		want := map[string]bool{}
		var p *protocol.Protocol
		if len(names) > 0 || subs != "" { // names in any spelling, subscription bits
			p, _ = a.Protocols.Load(ctx, obs.ServerVersion())
		}
		mask := usecase.EventsAll
		if v, ok := p.EnumValue("EventSubscription", "All"); ok {
			mask = uint32(v) //nolint:gosec // G115: a bitmask from the protocol description
		}
		for _, n := range names {
			if ev, ok := p.Event(n); ok {
				n = ev.Type
				if bit, ok := p.EnumValue("EventSubscription", ev.Subscription); ok {
					mask |= uint32(bit) //nolint:gosec // G115: a bitmask from the protocol description
				}
			}
			want[n] = true
		}
		if subs != "" {
			if mask, err = subscriptionMask(p, subs); err != nil {
				return usageError{err}
			}
		}
		if mask != usecase.EventsAll {
			if err := usecase.Resubscribe(ctx, obs, mask); err != nil {
				return err
			}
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

func eventsFlags(args []string) (subs string, names []string, err error) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--subscriptions":
			if i+1 >= len(args) {
				return "", nil, usagef("--subscriptions needs a value")
			}
			i++
			subs = args[i]
		case strings.HasPrefix(a, "--subscriptions="):
			subs = strings.TrimPrefix(a, "--subscriptions=")
		default:
			names = append(names, a)
		}
	}
	return subs, names, nil
}

// subscriptionMask ORs numbers and EventSubscription names (comma separated).
func subscriptionMask(p *protocol.Protocol, s string) (uint32, error) {
	var mask uint64
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if n, err := strconv.ParseUint(part, 0, 32); err == nil {
			mask |= n
			continue
		}
		v, ok := p.EnumValue("EventSubscription", part)
		if !ok {
			if names := p.EnumNames("EventSubscription"); len(names) > 0 {
				return 0, fmt.Errorf("unknown event subscription %q (one of: %s, or a number)", part, strings.Join(names, ", "))
			}
			return 0, fmt.Errorf("unknown event subscription %q: give a number (no protocol description available)", part)
		}
		mask |= uint64(v) //nolint:gosec // G115: a bitmask
	}
	return uint32(mask), nil //nolint:gosec // G115: bits above 31 are not defined
}
