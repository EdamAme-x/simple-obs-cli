// Package obs is a minimal obs-websocket v5 client.
package obs

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/coder/websocket"
)

// Event subscription bits (see obs-websocket protocol, EventSubscription).
const (
	EventsNone uint32 = 0
	EventsAll  uint32 = 0xFFF // General..Canvases, excludes high-volume events
)

type Event struct {
	EventType   string          `json:"eventType"`
	EventIntent uint32          `json:"eventIntent"`
	EventData   json.RawMessage `json:"eventData,omitempty"`
}

type response struct {
	RequestType   string `json:"requestType"`
	RequestID     string `json:"requestId"`
	RequestStatus struct {
		Result  bool   `json:"result"`
		Code    int    `json:"code"`
		Comment string `json:"comment"`
	} `json:"requestStatus"`
	ResponseData json.RawMessage `json:"responseData"`
}

type Client struct {
	conn    *websocket.Conn
	seq     atomic.Uint64
	mu      sync.Mutex
	pending map[string]chan *response
	done    chan struct{}
	err     error
	Events  chan Event
	// Version info from the Hello message.
	OBSWebSocketVersion string
}

type msg struct {
	Op int             `json:"op"`
	D  json.RawMessage `json:"d"`
}

// Dial connects, authenticates and identifies.
func Dial(ctx context.Context, url, password string, events uint32) (*Client, error) {
	conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{Subprotocols: []string{"obswebsocket.json"}})
	if err != nil {
		return nil, fmt.Errorf("connect %s: %w", url, err)
	}
	conn.SetReadLimit(64 << 20) // screenshots can be large
	c := &Client{conn: conn, pending: map[string]chan *response{}, done: make(chan struct{}), Events: make(chan Event, 256)}

	var hello struct {
		OBSWebSocketVersion string `json:"obsWebSocketVersion"`
		RPCVersion          int    `json:"rpcVersion"`
		Authentication      *struct {
			Challenge string `json:"challenge"`
			Salt      string `json:"salt"`
		} `json:"authentication"`
	}
	if err := c.expect(ctx, 0, &hello); err != nil {
		_ = conn.CloseNow()
		return nil, err
	}
	c.OBSWebSocketVersion = hello.OBSWebSocketVersion
	id := map[string]any{"rpcVersion": 1, "eventSubscriptions": events}
	if a := hello.Authentication; a != nil {
		if password == "" {
			_ = conn.CloseNow()
			return nil, errors.New("OBS requires a password: set it with --password, OBS_PASSWORD or the config file (obs-cli config)")
		}
		id["authentication"] = auth(password, a.Salt, a.Challenge)
	}
	if err := c.send(ctx, 1, id); err != nil {
		_ = conn.CloseNow()
		return nil, err
	}
	if err := c.expect(ctx, 2, nil); err != nil {
		_ = conn.CloseNow()
		return nil, err
	}
	// The connection outlives the dial context, so the reader must not use it.
	go c.readLoop() //nolint:gosec // G118: intentional, see above
	return c, nil
}

func auth(password, salt, challenge string) string {
	h := sha256.Sum256([]byte(password + salt))
	secret := base64.StdEncoding.EncodeToString(h[:])
	h = sha256.Sum256([]byte(secret + challenge))
	return base64.StdEncoding.EncodeToString(h[:])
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
	var m msg
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	if m.Op != op {
		return fmt.Errorf("unexpected op %d (want %d)", m.Op, op)
	}
	if v != nil {
		return json.Unmarshal(m.D, v)
	}
	return nil
}

func closeErr(err error) error {
	var ce websocket.CloseError
	if errors.As(err, &ce) {
		switch ce.Code {
		case 4009:
			return errors.New("authentication failed: wrong password")
		default:
			return fmt.Errorf("OBS closed the connection (%d): %s", ce.Code, ce.Reason)
		}
	}
	return err
}

func (c *Client) readLoop() {
	defer close(c.done)
	defer close(c.Events)
	for {
		_, b, err := c.conn.Read(context.Background())
		if err != nil {
			c.mu.Lock()
			c.err = closeErr(err)
			for _, ch := range c.pending {
				close(ch)
			}
			c.pending = nil
			c.mu.Unlock()
			return
		}
		var m msg
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		switch m.Op {
		case 5:
			var e Event
			if json.Unmarshal(m.D, &e) == nil {
				select {
				case c.Events <- e:
				default: // drop when nobody is listening
				}
			}
		case 7:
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

// Call sends a request and returns its responseData (may be nil).
func (c *Client) Call(ctx context.Context, requestType string, data any) (json.RawMessage, error) {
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

	d := map[string]any{"requestType": requestType, "requestId": id}
	if data != nil {
		d["requestData"] = data
	}
	if err := c.send(ctx, 6, d); err != nil {
		return nil, err
	}
	select {
	case r, ok := <-ch:
		if !ok {
			return nil, c.err
		}
		if !r.RequestStatus.Result {
			msg := fmt.Sprintf("%s failed (code %d)", requestType, r.RequestStatus.Code)
			if r.RequestStatus.Comment != "" {
				msg += ": " + r.RequestStatus.Comment
			}
			return nil, errors.New(msg)
		}
		return r.ResponseData, nil
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, ctx.Err()
	}
}

// Done is closed when the connection ends; Err then reports why.
func (c *Client) Done() <-chan struct{} { return c.done }
func (c *Client) Err() error            { return c.err }

func (c *Client) Close() error { return c.conn.Close(websocket.StatusNormalClosure, "") }
