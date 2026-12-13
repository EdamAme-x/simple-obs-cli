// Package obsws is a minimal obs-websocket v5 client.
package obsws

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/coder/websocket"

	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

// Dialer implements usecase.Dialer.
type Dialer struct{}

func (Dialer) Dial(ctx context.Context, url, password string, events uint32) (usecase.OBS, error) {
	return Dial(ctx, url, password, events)
}

// Client is one authenticated connection.
type Client struct {
	conn    *websocket.Conn
	version string
	seq     atomic.Uint64

	mu      sync.Mutex
	pending map[string]chan *response
	err     error

	done   chan struct{}
	events chan usecase.Event
}

var _ usecase.OBS = (*Client)(nil)

// Dial connects, authenticates and identifies.
func Dial(ctx context.Context, url, password string, events uint32) (*Client, error) {
	conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{Subprotocols: []string{Subprotocol}})
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(64 << 20) // screenshots can be large
	c := &Client{conn: conn, pending: map[string]chan *response{}, done: make(chan struct{}), events: make(chan usecase.Event, 256)}
	if err := c.handshake(ctx, password, events); err != nil {
		_ = conn.CloseNow()
		return nil, err
	}
	// The connection outlives the dial context, so the reader must not use it.
	go c.readLoop() //nolint:gosec // G118: intentional, see above
	return c, nil
}

func (c *Client) handshake(ctx context.Context, password string, events uint32) error {
	var h hello
	if err := c.expect(ctx, opHello, &h); err != nil {
		return err
	}
	c.version = h.OBSWebSocketVersion
	id := identify{RPCVersion: 1, EventSubscriptions: events}
	if a := h.Authentication; a != nil {
		if password == "" {
			return ErrPasswordRequired
		}
		id.Authentication = Auth(password, a.Salt, a.Challenge)
	}
	if err := c.send(ctx, opIdentify, id); err != nil {
		return err
	}
	return c.expect(ctx, opIdentified, nil)
}

func (c *Client) send(ctx context.Context, op int, d any) error {
	b, err := json.Marshal(map[string]any{"op": op, "d": d})
	if err != nil {
		return err
	}
	return c.conn.Write(ctx, websocket.MessageText, b)
}

func (c *Client) expect(ctx context.Context, op int, v any) error {
	_, b, err := c.conn.Read(ctx)
	if err != nil {
		return closeErr(err)
	}
	var m envelope
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("invalid message from server: %w", err)
	}
	if m.Op != op {
		return fmt.Errorf("unexpected message (op %d, want %d)", m.Op, op)
	}
	if v != nil {
		return json.Unmarshal(m.D, v)
	}
	return nil
}

func (c *Client) readLoop() {
	defer close(c.done)
	defer close(c.events)
	for {
		_, b, err := c.conn.Read(context.Background())
		if err != nil {
			c.fail(closeErr(err))
			return
		}
		var m envelope
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		switch m.Op {
		case opEvent:
			var e event
			if json.Unmarshal(m.D, &e) == nil {
				select {
				case c.events <- usecase.Event{Type: e.EventType, Data: e.EventData}:
				default: // nobody is reading events; never block responses
				}
			}
		case opResponse:
			var r response
			if json.Unmarshal(m.D, &r) != nil {
				continue
			}
			c.mu.Lock()
			ch := c.pending[r.RequestID]
			delete(c.pending, r.RequestID)
			c.mu.Unlock()
			if ch != nil {
				ch <- &r
			}
		}
	}
}

func (c *Client) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.err = err
	for _, ch := range c.pending {
		close(ch)
	}
	c.pending = nil
}

// Call sends a request and returns its responseData (nil when empty).
func (c *Client) Call(ctx context.Context, requestType string, data map[string]any) (json.RawMessage, error) {
	id := strconv.FormatUint(c.seq.Add(1), 10)
	ch := make(chan *response, 1)
	c.mu.Lock()
	if c.pending == nil {
		err := c.err
		c.mu.Unlock()
		return nil, err
	}
	c.pending[id] = ch
	c.mu.Unlock()

	if err := c.send(ctx, opRequest, request{RequestType: requestType, RequestID: id, RequestData: data}); err != nil {
		c.forget(id)
		return nil, err
	}
	select {
	case r, ok := <-ch:
		if !ok {
			return nil, c.Err()
		}
		if !r.RequestStatus.Result {
			return nil, &RequestError{RequestType: requestType, Code: r.RequestStatus.Code, Comment: r.RequestStatus.Comment}
		}
		return r.ResponseData, nil
	case <-ctx.Done():
		c.forget(id)
		return nil, ctx.Err()
	}
}

func (c *Client) forget(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.pending, id)
}

func (c *Client) Events() <-chan usecase.Event { return c.events }
func (c *Client) Done() <-chan struct{}        { return c.done }
func (c *Client) ServerVersion() string        { return c.version }

// Err reports why the connection ended (nil while open).
func (c *Client) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func (c *Client) Close() error { return c.conn.Close(websocket.StatusNormalClosure, "") }
