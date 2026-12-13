package obs_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/EdamAme-x/simple-obs-cli/internal/obs"
	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
)

func ctx(t *testing.T) context.Context {
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return c
}

func dial(t *testing.T, s *obstest.Server, pw string, ev uint32) *obs.Client {
	t.Helper()
	c, err := obs.Dial(ctx(t), s.URL, pw, ev)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestAuthKnownAnswer(t *testing.T) {
	// Independent reference (Python hashlib) for the example values in the obs-websocket protocol docs.
	const want = "1Ct943GAT+6YQUUX47Ia/ncufilbe6+oD6lY+5kaCu4="
	got := obstest.Auth("supersecretpassword", "lM1GncleQOaCu9lT1yeUZhFYnqhsLLP1G5lAGo3ixaI=", "+IxH4CnCiqpX1rM9scsNynZzbOe4KhDeYcTNS3PDaeY=")
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestDialNoAuth(t *testing.T) {
	s := obstest.New(t, "")
	c := dial(t, s, "", obs.EventsNone)
	if c.OBSWebSocketVersion != "5.6.0" {
		t.Errorf("version %q", c.OBSWebSocketVersion)
	}
	id := s.Identifies()[0]
	if id["rpcVersion"] != float64(1) || id["eventSubscriptions"] != float64(0) {
		t.Errorf("identify payload %v", id)
	}
	if _, ok := id["authentication"]; ok {
		t.Error("authentication sent without challenge")
	}
}

func TestDialAuth(t *testing.T) {
	s := obstest.New(t, "pw")
	dial(t, s, "pw", obs.EventsAll)
	if got := s.Identifies()[0]["eventSubscriptions"]; got != float64(obs.EventsAll) {
		t.Errorf("eventSubscriptions %v", got)
	}
}

func TestDialErrors(t *testing.T) {
	s := obstest.New(t, "pw")
	for _, tc := range []struct{ name, url, pw, want string }{
		{"wrong password", s.URL, "nope", "wrong password"},
		{"missing password", s.URL, "", "requires a password"},
		{"refused", "ws://127.0.0.1:1", "", "connect ws://127.0.0.1:1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := obs.Dial(ctx(t), tc.url, tc.pw, 0)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

// server runs a custom websocket handler.
func server(t *testing.T, fn func(context.Context, *websocket.Conn)) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		fn(r.Context(), c)
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

func TestDialProtocolErrors(t *testing.T) {
	cases := map[string]func(context.Context, *websocket.Conn){
		"wrong op": func(ctx context.Context, c *websocket.Conn) {
			c.Write(ctx, websocket.MessageText, []byte(`{"op":7,"d":{}}`))
		},
		"invalid json": func(ctx context.Context, c *websocket.Conn) { c.Write(ctx, websocket.MessageText, []byte(`not json`)) },
		"close code":   func(ctx context.Context, c *websocket.Conn) { c.Close(4010, "UnsupportedRpcVersion") },
		"no identified": func(ctx context.Context, c *websocket.Conn) {
			c.Write(ctx, websocket.MessageText, []byte(`{"op":0,"d":{"rpcVersion":1}}`))
			c.Read(ctx)
			c.Write(ctx, websocket.MessageText, []byte(`{"op":5,"d":{}}`))
		},
	}
	for name, fn := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := obs.Dial(ctx(t), server(t, fn), "", 0); err == nil {
				t.Fatal("expected error")
			}
		})
	}
	t.Run("http server", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		defer srv.Close()
		if _, err := obs.Dial(ctx(t), "ws"+strings.TrimPrefix(srv.URL, "http"), "", 0); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestCall(t *testing.T) {
	s := obstest.New(t, "")
	c := dial(t, s, "", 0)
	res, err := c.Call(ctx(t), "GetVersion", nil)
	if err != nil || !strings.Contains(string(res), `"obsVersion":"31.0.0"`) {
		t.Fatalf("%s %v", res, err)
	}
	if _, err := c.Call(ctx(t), "SetInputMute", map[string]any{"inputName": "Mic", "inputMuted": true}); err != nil {
		t.Fatal(err)
	}
	r := s.Requests()[1]
	if r.Type != "SetInputMute" || r.Data["inputName"] != "Mic" || r.Data["inputMuted"] != true {
		t.Errorf("request %+v", r)
	}
	if s.Requests()[0].Data != nil {
		t.Error("nil data must omit requestData")
	}
}

func TestCallFailure(t *testing.T) {
	s := obstest.New(t, "")
	c := dial(t, s, "", 0)
	_, err := c.Call(ctx(t), "SetCurrentProgramScene", map[string]any{"sceneName": "X"})
	if err == nil || err.Error() != "SetCurrentProgramScene failed (code 600): No source was found by the name of `X`." {
		t.Fatalf("got %v", err)
	}
	s.Handle("Bare", func(map[string]any) (any, int, string) { return nil, 500, "" })
	if _, err := c.Call(ctx(t), "Bare", nil); err == nil || err.Error() != "Bare failed (code 500)" {
		t.Fatalf("got %v", err)
	}
}

func TestCallTimeoutThenRecover(t *testing.T) {
	s := obstest.New(t, "")
	s.Handle("Hang", obstest.NoReply)
	c := dial(t, s, "", 0)
	tctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := c.Call(tctx, "Hang", nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	if _, err := c.Call(ctx(t), "GetVersion", nil); err != nil {
		t.Fatalf("client unusable after timeout: %v", err)
	}
}

func TestConcurrentCalls(t *testing.T) {
	s := obstest.New(t, "")
	s.Handle("Echo", func(d map[string]any) (any, int, string) { return d, 100, "" })
	c := dial(t, s, "", 0)
	var wg sync.WaitGroup
	errs := make(chan error, 100)
	for i := range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := c.Call(ctx(t), "Echo", map[string]any{"i": i})
			if err != nil {
				errs <- err
			} else if want := fmt.Sprintf(`{"i":%d}`, i); string(res) != want {
				errs <- fmt.Errorf("got %s want %s", res, want)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestDisconnect(t *testing.T) {
	s := obstest.New(t, "")
	s.Handle("Hang", obstest.NoReply)
	c := dial(t, s, "", 0)
	done := make(chan error, 1)
	go func() { _, err := c.Call(ctx(t), "Hang", nil); done <- err }()
	for len(s.Requests()) == 0 {
		time.Sleep(time.Millisecond)
	}
	s.DropAll()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("pending call succeeded after disconnect")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("pending call not released on disconnect")
	}
	<-c.Done()
	if c.Err() == nil {
		t.Error("Err() nil after disconnect")
	}
	if _, err := c.Call(ctx(t), "GetVersion", nil); err == nil {
		t.Error("call on closed client succeeded")
	}
	if _, ok := <-c.Events; ok {
		t.Error("Events not closed")
	}
}

func TestEvents(t *testing.T) {
	s := obstest.New(t, "")
	s.Event("CurrentProgramSceneChanged", map[string]any{"sceneName": "Scene 2"})
	c := dial(t, s, "", obs.EventsAll)
	select {
	case e := <-c.Events:
		if e.EventType != "CurrentProgramSceneChanged" || !strings.Contains(string(e.EventData), "Scene 2") {
			t.Fatalf("event %+v", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no event")
	}
}

func TestEventsDroppedWhenNotRead(t *testing.T) {
	s := obstest.New(t, "")
	for range 1000 { // more than the buffer: must not block request handling
		s.Event("X", nil)
	}
	c := dial(t, s, "", obs.EventsAll)
	if _, err := c.Call(ctx(t), "GetVersion", nil); err != nil {
		t.Fatal(err)
	}
}
