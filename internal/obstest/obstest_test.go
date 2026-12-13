package obstest_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/coder/websocket"

	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
)

// The fake server must behave like obs-websocket for the protocol basics.
func TestFakeServerProtocol(t *testing.T) {
	s := obstest.New(t, "")
	ctx := context.Background()
	c, _, err := websocket.Dial(ctx, s.URL, &websocket.DialOptions{Subprotocols: []string{"obswebsocket.json"}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	read := func() map[string]any {
		_, b, err := c.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	write := func(v any) {
		b, _ := json.Marshal(v)
		if err := c.Write(ctx, websocket.MessageText, b); err != nil {
			t.Fatal(err)
		}
	}
	if h := read(); h["op"] != float64(0) {
		t.Fatal(h)
	}
	write(map[string]any{"op": 1, "d": map[string]any{"rpcVersion": 1}})
	if m := read(); m["op"] != float64(2) {
		t.Fatal(m)
	}
	write(map[string]any{"op": 6, "d": map[string]any{"requestType": "Nope", "requestId": "1"}})
	m := read()["d"].(map[string]any)
	if m["requestId"] != "1" || m["requestStatus"].(map[string]any)["code"] != float64(204) {
		t.Fatal(m)
	}
	if len(s.Requests()) != 1 || len(s.Identifies()) != 1 {
		t.Fatal(s.Requests())
	}
}

func TestProtocolFixtureParses(t *testing.T) {
	p := obstest.Protocol(t)
	if len(p.Requests) < 10 || len(p.Events) < 3 {
		t.Fatalf("%d requests, %d events", len(p.Requests), len(p.Events))
	}
	if obstest.Context(t).Err() != nil {
		t.Fatal("context already done")
	}
}
