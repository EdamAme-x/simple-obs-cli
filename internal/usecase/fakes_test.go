package usecase_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/connection"
	"github.com/EdamAme-x/simple-obs-cli/internal/domain/release"
	"github.com/EdamAme-x/simple-obs-cli/internal/infra/obsws"
	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

// memCache is an in-memory usecase.Cache.
type memCache struct {
	mu    sync.Mutex
	files map[string][]byte
	times map[string]time.Time
	now   func() time.Time
	fail  bool
}

func newCache(now func() time.Time) *memCache {
	return &memCache{files: map[string][]byte{}, times: map[string]time.Time{}, now: now}
}

func (c *memCache) Read(k string) ([]byte, time.Time, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, ok := c.files[k]
	if !ok {
		return nil, time.Time{}, os.ErrNotExist
	}
	return b, c.times[k], nil
}

func (c *memCache) Write(k string, b []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fail {
		return errors.New("disk full")
	}
	c.files[k], c.times[k] = b, c.now()
	return nil
}

func (c *memCache) put(k string, b []byte, at time.Time) {
	c.files[k], c.times[k] = b, at
}

// clock is a settable time source.
type clock struct{ t time.Time }

func (c *clock) Now() time.Time { return c.t }

// protoSource serves protocol.json per version.
type protoSource struct {
	mu    sync.Mutex
	data  map[string][]byte // "" = latest
	calls []string
	err   error
	delay time.Duration
}

func (s *protoSource) Fetch(ctx context.Context, v string) ([]byte, error) {
	s.mu.Lock()
	s.calls = append(s.calls, v)
	s.mu.Unlock()
	if s.delay > 0 {
		select {
		case <-time.After(s.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if s.err != nil {
		return nil, s.err
	}
	b, ok := s.data[v]
	if !ok {
		return nil, usecase.ErrNotFound
	}
	return b, nil
}

// relSource is a fake ReleaseSource.
type relSource struct {
	mu        sync.Mutex
	manifests map[string]*release.Manifest // "" = latest
	bins      map[string][]byte
	err       error
	delay     time.Duration
	calls     int
}

func (r *relSource) Manifest(ctx context.Context, v string) (*release.Manifest, error) {
	r.mu.Lock()
	r.calls++
	r.mu.Unlock()
	if r.delay > 0 {
		select {
		case <-time.After(r.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if r.err != nil {
		return nil, r.err
	}
	m, ok := r.manifests[v]
	if !ok {
		return nil, usecase.ErrNotFound
	}
	return m, nil
}

func (r *relSource) Download(_ context.Context, a release.Asset) ([]byte, error) {
	b, ok := r.bins[a.URL]
	if !ok {
		return nil, usecase.ErrNotFound
	}
	return b, nil
}

type replacer struct {
	target string
	bin    []byte
	err    error
}

func (r *replacer) Replace(t string, b []byte) error { r.target, r.bin = t, b; return r.err }

type localFunc func() *connection.Local

func (f localFunc) Detect() *connection.Local { return f() }

// fakeOBS is a scripted usecase.OBS.
type fakeOBS struct {
	version string
	replies map[string]string
	errs    map[string]error
	calls   []string
	events  chan usecase.Event
	err     error
}

func (f *fakeOBS) Call(_ context.Context, t string, _ map[string]any) (json.RawMessage, error) {
	f.calls = append(f.calls, t)
	if err := f.errs[t]; err != nil {
		return nil, err
	}
	return json.RawMessage(f.replies[t]), nil
}
func (f *fakeOBS) Send(context.Context, json.RawMessage) (json.RawMessage, error) {
	return nil, errors.New("fakeOBS: Send")
}
func (f *fakeOBS) Events() <-chan usecase.Event { return f.events }
func (f *fakeOBS) Done() <-chan struct{}        { return nil }
func (f *fakeOBS) Err() error                   { return f.err }
func (f *fakeOBS) ServerVersion() string        { return f.version }
func (f *fakeOBS) Close() error                 { return nil }

// dialObs connects to a fake obs-websocket server.
func dialObs(t *testing.T) (*obstest.Server, usecase.OBS) {
	t.Helper()
	s := obstest.New(t, "")
	c, err := obsws.Dial(obstest.Context(t), s.URL, "", usecase.EventsAll)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return s, c
}
