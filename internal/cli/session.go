package cli

import (
	"context"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

// session connects to OBS (without events), warms the caches and returns a context bounded by
// the request timeout. Call the returned close function when done.
// With needProtocol, the description of the last server seen is decoded in the
// background while connecting.
func (a *App) session(ctx context.Context, e *env, needProtocol bool) (*usecase.Session, context.Context, func(), error) {
	var pre *usecase.ProtocolFuture
	if needProtocol {
		si, _ := a.Protocols.LastServer()
		pre = a.Protocols.Prefetch(ctx, si.WebSocketVersion)
	}
	obs, s, err := a.Connector.Connect(ctx, a.layers(e), usecase.EventsNone)
	if err != nil {
		return nil, nil, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, requestBudget(s.Timeout))
	sess := a.Protocols.Warm(ctx, obs, pre)
	return sess, ctx, func() { cancel(); _ = obs.Close() }, nil
}

// requestBudget gives a command several timeouts' worth of time for its requests.
func requestBudget(t time.Duration) time.Duration { return 6 * t }
