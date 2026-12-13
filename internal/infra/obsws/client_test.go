package obsws_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/EdamAme-x/simple-obs-cli/internal/infra/obsws"
	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

func dial(t *testing.T, s *obstest.Server, pw string, ev uint32) *obsws.Client {
	t.Helper()
	c, err := obsws.Dial(obstest.Context(t), s.URL, pw, ev)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestAuthMatchesSpec(t *testing.T) {
	// Example from the obs-websocket protocol documentation.
	if got := obsws.Auth("supersecretpassword", "lM1GncleQOaCu9lT1yeUZhFYnqhsLLP1G5lAGo3ixaI=", "+IxH4CnCiqpX1rM9scsNynZzbOe4KhDeYcTNS3PDaeY="); got != "1Ct943GAT+6YQUUX47Ia/ncufilbe6+oD6lY+5kaCu4=" {
		t.Fatal(got)
	}
	if obsws.Auth("a", "b", "c") != obstest.Auth("a", "b", "c") {
		t.Fatal("fake server disagrees with client")
	}
}

func TestCallAndVersion(t *testing.T) {
	s := obstest.New(t, "")
	c := dial(t, s, "", usecase.EventsNone)
	if c.ServerVersion() != "5.6.0" {
		t.Fatal(c.ServerVersion())
	}
	b, err := c.Call(obstest.Context(t), "GetVersion", nil)
	if err != nil || !strings.Contains(string(b), "31.0.0") {
		t.Fatalf("%s %v", b, err)
	}
	if _, err := c.Call(obstest.Context(t), "SetInputMute", map[string]any{"inputName": "Mic", "inputMuted": true}); err != nil {
		t.Fatal(err)
	}
	r := s.Requests()
	if r[len(r)-1].Data["inputMuted"] != true {
		t.Fatalf("%+v", r)
	}
	if s.Identifies()[0]["eventSubscriptions"] != float64(0) {
		t.Fatalf("%+v", s.Identifies())
	}
	if c.Err() != nil {
		t.Fatal(c.Err())
	}
}

func TestRequestError(t *testing.T) {
	s := obstest.New(t, "")
	c := dial(t, s, "", 0)
	_, err := c.Call(obstest.Context(t), "SetCurrentProgramScene", map[string]any{"sceneName": "nope"})
	var re *obsws.RequestError
	if !errors.As(err, &re) || re.Code != 600 || re.RequestType != "SetCurrentProgramScene" || !strings.Contains(err.Error(), "code 600): No source") {
		t.Fatalf("%v", err)
	}
	_, err = c.Call(obstest.Context(t), "Bogus", nil)
	if !errors.As(err, &re) || re.Code != 204 {
		t.Fatal(err)
	}
	if (&obsws.RequestError{RequestType: "X", Code: 1}).Error() != "X failed (code 1)" {
		t.Fatal("format without comment")
	}
}

func TestAuth(t *testing.T) {
	s := obstest.New(t, "pw")
	if _, err := obsws.Dial(obstest.Context(t), s.URL, "", 0); !errors.Is(err, obsws.ErrPasswordRequired) {
		t.Fatal(err)
	}
	if _, err := obsws.Dial(obstest.Context(t), s.URL, "wrong", 0); !errors.Is(err, obsws.ErrAuthFailed) {
		t.Fatal(err)
	}
	c := dial(t, s, "pw", 0)
	if _, err := c.Call(obstest.Context(t), "GetStats", nil); err != nil {
		t.Fatal(err)
	}
}

func TestEvents(t *testing.T) {
	s := obstest.New(t, "")
	s.Event("SceneCreated", map[string]any{"sceneName": "A"})
	c := dial(t, s, "", usecase.EventsAll)
	select {
	case e := <-c.Events():
		if e.Type != "SceneCreated" || !strings.Contains(string(e.Data), `"A"`) {
			t.Fatalf("%+v", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no event")
	}
}

func TestTimeoutAndDisconnect(t *testing.T) {
	s := obstest.New(t, "")
	s.Handle("Slow", obstest.NoReply)
	c := dial(t, s, "", 0)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := c.Call(ctx, "Slow", nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	// A pending call fails when the connection drops.
	errc := make(chan error, 1)
	go func() { _, err := c.Call(context.Background(), "Slow", nil); errc <- err }()
	time.Sleep(100 * time.Millisecond)
	s.DropAll()
	select {
	case err := <-errc:
		if err == nil {
			t.Fatal("no error after disconnect")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("call hung after disconnect")
	}
	<-c.Done()
	if c.Err() == nil {
		t.Fatal("Err() nil after disconnect")
	}
	if _, err := c.Call(context.Background(), "GetStats", nil); err == nil {
		t.Fatal("call on a closed client succeeded")
	}
	if _, ok := <-c.Events(); ok {
		t.Fatal("events channel not closed")
	}
}

// rawServer runs fn on the server side of a websocket connection.
func rawServer(t *testing.T, fn func(ctx context.Context, c *websocket.Conn)) string {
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

func TestHandshakeErrors(t *testing.T) {
	send := func(ctx context.Context, c *websocket.Conn, s string) {
		_ = c.Write(ctx, websocket.MessageText, []byte(s))
	}
	cases := map[string]struct {
		fn   func(ctx context.Context, c *websocket.Conn)
		want string
	}{
		"bad json": {func(ctx context.Context, c *websocket.Conn) { send(ctx, c, "{") }, "invalid message"},
		"wrong op": {func(ctx context.Context, c *websocket.Conn) { send(ctx, c, `{"op":7,"d":{}}`) }, "unexpected message"},
		"closed":   {func(_ context.Context, c *websocket.Conn) { _ = c.Close(4010, "Unsupported") }, "OBS closed the connection (4010): Unsupported"},
		"not ident": {func(ctx context.Context, c *websocket.Conn) {
			send(ctx, c, `{"op":0,"d":{}}`)
			_, _, _ = c.Read(ctx)
			send(ctx, c, `{"op":0,"d":{}}`)
		}, "unexpected message"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := obsws.Dial(obstest.Context(t), rawServer(t, tc.fn), "", 0)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%v", err)
			}
		})
	}
	if _, err := obsws.Dial(obstest.Context(t), "ws://127.0.0.1:1", "", 0); err == nil {
		t.Fatal("dial to closed port succeeded")
	}
}

func TestIgnoresGarbageAndUnknownResponses(t *testing.T) {
	url := rawServer(t, func(ctx context.Context, c *websocket.Conn) {
		w := func(s string) { _ = c.Write(ctx, websocket.MessageText, []byte(s)) }
		w(`{"op":0,"d":{"obsWebSocketVersion":"5.7.0"}}`)
		_, _, _ = c.Read(ctx)
		w(`{"op":2,"d":{}}`)
		_, b, _ := c.Read(ctx)
		var m struct {
			D struct {
				RequestID string `json:"requestId"`
			} `json:"d"`
		}
		_ = json.Unmarshal(b, &m)
		w("garbage")
		w(`{"op":7,"d":"bad"}`)
		w(`{"op":5,"d":"bad"}`)
		w(`{"op":7,"d":{"requestId":"other","requestStatus":{"result":true}}}`)
		w(`{"op":7,"d":{"requestId":"` + m.D.RequestID + `","requestStatus":{"result":true,"code":100},"responseData":{"ok":1}}}`)
		_, _, _ = c.Read(ctx)
	})
	c, err := obsws.Dial(obstest.Context(t), url, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	b, err := c.Call(obstest.Context(t), "X", nil)
	if err != nil || string(b) != `{"ok":1}` {
		t.Fatalf("%s %v", b, err)
	}
	var d usecase.Dialer = obsws.Dialer{}
	if _, err := d.Dial(obstest.Context(t), "ws://127.0.0.1:1", "", 0); err == nil {
		t.Fatal("Dialer.Dial to closed port succeeded")
	}
}
