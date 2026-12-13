package obs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// fakeOBS speaks just enough obs-websocket v5 for tests.
func fakeOBS(t *testing.T, password string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"obswebsocket.json"}})
		if err != nil {
			return
		}
		ctx := context.Background()
		send := func(op int, d any) {
			b, _ := json.Marshal(map[string]any{"op": op, "d": d})
			c.Write(ctx, websocket.MessageText, b)
		}
		hello := map[string]any{"obsWebSocketVersion": "5.6.0", "rpcVersion": 1}
		if password != "" {
			hello["authentication"] = map[string]string{"challenge": "ch", "salt": "sa"}
		}
		send(0, hello)
		var m struct {
			Op int `json:"op"`
			D  map[string]any
		}
		_, b, _ := c.Read(ctx)
		json.Unmarshal(b, &m)
		if password != "" && m.D["authentication"] != auth(password, "sa", "ch") {
			c.Close(4009, "Authentication failed.")
			return
		}
		send(2, map[string]any{"negotiatedRpcVersion": 1})
		send(5, map[string]any{"eventType": "SceneNameChanged", "eventIntent": 4})
		for {
			_, b, err := c.Read(ctx)
			if err != nil {
				return
			}
			json.Unmarshal(b, &m)
			ok := m.D["requestType"] == "GetVersion"
			send(7, map[string]any{"requestType": m.D["requestType"], "requestId": m.D["requestId"],
				"requestStatus": map[string]any{"result": ok, "code": map[bool]int{true: 100, false: 204}[ok]},
				"responseData":  map[string]any{"obsVersion": "31.0.0"}})
		}
	}))
}

func TestClient(t *testing.T) {
	srv := fakeOBS(t, "secret")
	defer srv.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := Dial(ctx, url, "wrong", 0); err == nil || !strings.Contains(err.Error(), "wrong password") {
		t.Fatalf("want auth error, got %v", err)
	}
	if _, err := Dial(ctx, url, "", 0); err == nil || !strings.Contains(err.Error(), "requires a password") {
		t.Fatalf("want password-required error, got %v", err)
	}
	c, err := Dial(ctx, url, "secret", EventsAll)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	res, err := c.Call(ctx, "GetVersion", nil)
	if err != nil || !strings.Contains(string(res), "31.0.0") {
		t.Fatalf("GetVersion: %s %v", res, err)
	}
	if _, err := c.Call(ctx, "Nope", nil); err == nil || !strings.Contains(err.Error(), "code 204") {
		t.Fatalf("want request error, got %v", err)
	}
	if e := <-c.Events; e.EventType != "SceneNameChanged" {
		t.Fatalf("event: %+v", e)
	}
}
