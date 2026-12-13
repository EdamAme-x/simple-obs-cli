package obsws_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

func reply(t *testing.T, b json.RawMessage) (op int, d map[string]any) {
	t.Helper()
	var m struct {
		Op int            `json:"op"`
		D  map[string]any `json:"d"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("%s: %v", b, err)
	}
	return m.Op, m.D
}

func TestSendRequestAndBatch(t *testing.T) {
	s := obstest.New(t, "")
	c := dial(t, s, "", usecase.EventsNone)
	ctx := obstest.Context(t)

	b, err := c.Send(ctx, json.RawMessage(`{"op":6,"d":{"requestType":"GetVersion"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if op, d := reply(t, b); op != 7 || d["requestId"] == "" || d["requestType"] != "GetVersion" {
		t.Fatalf("%s", b)
	}
	// A requestId given by the caller is kept; Call and Send share the id space safely.
	b, err = c.Send(ctx, json.RawMessage(`{"op":8,"d":{"requestId":"mine","requests":[{"requestType":"GetVersion"},{"requestType":"Nope"}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	op, d := reply(t, b)
	if op != 9 || d["requestId"] != "mine" || len(d["results"].([]any)) != 2 {
		t.Fatalf("%s", b)
	}
	if _, err := c.Call(ctx, "GetVersion", nil); err != nil {
		t.Fatal(err)
	}
	// A message without d still gets a requestId.
	if b, err = c.Send(ctx, json.RawMessage(`{"op":6}`)); err != nil {
		t.Fatal(err)
	} else if _, d := reply(t, b); d["requestId"] == "" {
		t.Fatalf("%s", b)
	}
}

func TestSendReidentifyAndOtherOps(t *testing.T) {
	s := obstest.New(t, "")
	c := dial(t, s, "", usecase.EventsNone)
	ctx := obstest.Context(t)
	b, err := c.Send(ctx, json.RawMessage(`{"op":3,"d":{"eventSubscriptions":65536}}`))
	if err != nil {
		t.Fatal(err)
	}
	if op, _ := reply(t, b); op != 2 {
		t.Fatalf("%s", b)
	}
	if ids := s.Identifies(); ids[len(ids)-1]["eventSubscriptions"] != float64(65536) {
		t.Fatalf("%v", ids)
	}
	// Ops without a reply are written and return nothing.
	if b, err := c.Send(ctx, json.RawMessage(`{"op":5,"d":{}}`)); err != nil || b != nil {
		t.Fatalf("%s %v", b, err)
	}
	for _, bad := range []string{`{}`, `[]`, `{"op":"6"}`, `nope`} {
		if _, err := c.Send(ctx, json.RawMessage(bad)); err == nil || !strings.Contains(err.Error(), "invalid message") {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func TestSendTimeoutAndClosed(t *testing.T) {
	s := obstest.New(t, "")
	s.Handle("Hang", obstest.NoReply)
	c := dial(t, s, "", usecase.EventsNone)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := c.Send(ctx, json.RawMessage(`{"op":6,"d":{"requestType":"Hang"}}`)); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	// The server never answers a Reidentify with op 2 when the connection is gone.
	s.DropAll()
	<-c.Done()
	for _, m := range []string{`{"op":6,"d":{"requestType":"GetVersion"}}`, `{"op":3,"d":{}}`} {
		if _, err := c.Send(context.Background(), json.RawMessage(m)); err == nil {
			t.Errorf("%s: sent on a closed connection", m)
		}
	}
}

// A Reidentify with a cancelled context returns an error instead of waiting.
// (coder/websocket then closes the connection: a cancelled write is fatal.)
func TestSendReidentifyCancelled(t *testing.T) {
	s := obstest.New(t, "")
	c := dial(t, s, "", usecase.EventsNone)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Send(ctx, json.RawMessage(`{"op":3,"d":{}}`)); err == nil {
		t.Fatal("no error")
	}
}
