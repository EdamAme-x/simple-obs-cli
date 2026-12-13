package usecase

import (
	"context"
	"fmt"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/connection"
)

// Connector resolves connection settings and dials OBS.
type Connector struct {
	Dialer Dialer
	Local  LocalSettings
}

// Resolve merges settings layers with OBS's local settings.
func (c *Connector) Resolve(layers []connection.NamedLayer) (connection.Settings, *connection.Local, error) {
	var local *connection.Local
	if c.Local != nil {
		local = c.Local.Detect()
	}
	s, err := connection.Resolve(layers, local)
	return s, local, err
}

// ConnectError is a failed connection with a hint for the user.
type ConnectError struct {
	Err  error
	Hint string
}

func (e *ConnectError) Error() string {
	if e.Hint == "" {
		return e.Err.Error()
	}
	return e.Err.Error() + "\nhint: " + e.Hint
}

func (e *ConnectError) Unwrap() error { return e.Err }

// Connect resolves settings and dials within the configured timeout.
func (c *Connector) Connect(ctx context.Context, layers []connection.NamedLayer, events uint32) (OBS, connection.Settings, error) {
	s, local, err := c.Resolve(layers)
	if err != nil {
		return nil, s, err
	}
	dctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	obs, err := c.Dialer.Dial(dctx, s.URL, s.Password, events)
	if err != nil {
		return nil, s, &ConnectError{Err: fmt.Errorf("connect %s: %w", s.URL, err), Hint: hint(s, local)}
	}
	return obs, s, nil
}

func hint(s connection.Settings, local *connection.Local) string {
	switch {
	case local != nil && !local.ServerEnabled:
		return "enable it in OBS: Tools > WebSocket Server Settings > Enable WebSocket server"
	case local == nil && connection.IsLoopback(s.URL):
		return "is OBS running with the WebSocket server enabled (Tools > WebSocket Server Settings)?"
	}
	return ""
}
