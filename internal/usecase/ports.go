// Package usecase holds obs-cli's application logic. It depends only on the
// domain packages and on the interfaces below, which infra packages implement.
package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/connection"
	"github.com/EdamAme-x/simple-obs-cli/internal/domain/release"
)

// Event is an obs-websocket event.
type Event struct {
	Type string
	Data json.RawMessage
}

// OBS is a connected obs-websocket session.
type OBS interface {
	Call(ctx context.Context, requestType string, data map[string]any) (json.RawMessage, error)
	// Send writes a raw obs-websocket message and returns the raw reply (see obsws.Client.Send).
	Send(ctx context.Context, msg json.RawMessage) (json.RawMessage, error)
	Events() <-chan Event
	Done() <-chan struct{}
	Err() error
	// ServerVersion is the obs-websocket version announced on connect.
	ServerVersion() string
	Close() error
}

// Dialer opens OBS sessions. events is an obs-websocket EventSubscription bitmask.
type Dialer interface {
	Dial(ctx context.Context, url, password string, events uint32) (OBS, error)
}

// Event subscription masks.
const (
	EventsNone uint32 = 0
	EventsAll  uint32 = 0xFFF // General..Canvases; excludes high-volume events
)

// LocalSettings finds OBS's own WebSocket settings on this machine.
type LocalSettings interface {
	Detect() *connection.Local
}

// ProtocolSource downloads protocol.json for an obs-websocket version ("" = latest).
type ProtocolSource interface {
	Fetch(ctx context.Context, version string) ([]byte, error)
}

// Cache stores small files across runs.
type Cache interface {
	Read(key string) (data []byte, modTime time.Time, err error)
	Write(key string, data []byte) error
}

// ReleaseSource reads update manifests and downloads verified binaries.
type ReleaseSource interface {
	Manifest(ctx context.Context, version string) (*release.Manifest, error)
	Download(ctx context.Context, a release.Asset) ([]byte, error)
}

// BinaryReplacer atomically replaces an executable ("" = the running one).
type BinaryReplacer interface {
	Replace(target string, binary []byte) error
}

// Clock returns the current time.
type Clock func() time.Time

// ErrNotFound is returned by sources for missing versions.
var ErrNotFound = errors.New("not found")
