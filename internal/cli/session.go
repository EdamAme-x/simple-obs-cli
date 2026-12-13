package cli

import (
	"context"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

// session connects to OBS (without events), warms the caches and returns a context bounded by
// the request timeout. Call the returned close function when done.
func (a *App) session(ctx context.Context, e *env) (*usecase.Session, context.Context, func(), error) {
	obs, s, err := a.Connector.Connect(ctx, a.layers(e), usecase.EventsNone)
	if err != nil {
		return nil, nil, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, requestBudget(s.Timeout))
	sess := a.Protocols.Warm(ctx, obs)
	return sess, ctx, func() { cancel(); _ = obs.Close() }, nil
}

// requestBudget gives a command several timeouts' worth of time for its requests.
func requestBudget(t time.Duration) time.Duration { return 6 * t }
