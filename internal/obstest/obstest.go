// Package obstest provides an in-process fake obs-websocket v5 server for tests.
package obstest

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/coder/websocket"
)

// Handler answers one request. Return code 100 for success.
type Handler func(data map[string]any) (resp any, code int, comment string)

// NoReply makes the server swallow a request (to test timeouts).
var NoReply Handler = func(map[string]any) (any, int, string) { return nil, -1, "" }

// Request is a request the server received.
type Request struct {
	Type string
	Data map[string]any
}

type Server struct {
	srv      *httptest.Server
	URL      string // ws://127.0.0.1:port
	Port     int
	Password string

	mu         sync.Mutex
	handlers   map[string]Handler
	events     []map[string]any
	requests   []Request
	identifies []map[string]any
	batches    []map[string]any
	conns      []*websocket.Conn
}

// TinyPNG is a 1x1 PNG served by the default GetSourceScreenshot handler.
var TinyPNG, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")

// New starts a server; password "" disables authentication.
func New(t testing.TB, password string) *Server {
	s := &Server{Password: password, handlers: defaults()}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	s.URL = "ws" + strings.TrimPrefix(s.srv.URL, "http")
	u, _ := url.Parse(s.srv.URL)
	s.Port, _ = strconv.Atoi(u.Port())
	return s
}

func (s *Server) Close() {
	s.mu.Lock()
	for _, c := range s.conns {
		c.CloseNow()
	}
	s.mu.Unlock()
	s.srv.Close()
}

// Handle overrides the handler for a request type.
func (s *Server) Handle(typ string, h Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handlers[typ] = h
}

// Event queues an event that is sent right after identification.
func (s *Server) Event(typ string, data map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, map[string]any{"eventType": typ, "eventIntent": 1, "eventData": data})
}

// Requests returns the requests received so far.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

// Batches returns the RequestBatch messages (op 8) received.
func (s *Server) Batches() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]map[string]any(nil), s.batches...)
}

// Identifies returns the Identify payloads received so far.
func (s *Server) Identifies() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]map[string]any(nil), s.identifies...)
}

// DropAll closes every client connection abruptly.
func (s *Server) DropAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.conns {
		c.CloseNow()
	}
}

// Auth computes the obs-websocket authentication string.
func Auth(password, salt, challenge string) string {
	h := sha256.Sum256([]byte(password + salt))
	h = sha256.Sum256([]byte(base64.StdEncoding.EncodeToString(h[:]) + challenge))
	return base64.StdEncoding.EncodeToString(h[:])
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"obswebsocket.json"}})
	if err != nil {
		return
	}
	c.SetReadLimit(1 << 20)
	s.mu.Lock()
	s.conns = append(s.conns, c)
	s.mu.Unlock()
	ctx := r.Context()
	var wmu sync.Mutex
	send := func(op int, d any) {
		b, _ := json.Marshal(map[string]any{"op": op, "d": d})
		wmu.Lock()
		defer wmu.Unlock()
		_ = c.Write(ctx, websocket.MessageText, b)
	}
	read := func() (int, map[string]any, bool) {
		_, b, err := c.Read(ctx)
		if err != nil {
			return 0, nil, false
		}
		var m struct {
			Op int            `json:"op"`
			D  map[string]any `json:"d"`
		}
		if json.Unmarshal(b, &m) != nil {
			return 0, nil, false
		}
		return m.Op, m.D, true
	}

	hello := map[string]any{"obsWebSocketVersion": "5.6.0", "rpcVersion": 1}
	if s.Password != "" {
		hello["authentication"] = map[string]string{"challenge": "+IxH4CnCiqpX1rM9scsNynZzbOe4KhDeYcTNS3PDaeY=", "salt": "lM1GncleQOaCu9lT1yeUZhFYnqhsLLP1G5lAGo3ixaI="}
	}
	send(0, hello)
	op, d, ok := read()
	if !ok || op != 1 {
		c.Close(4007, "NotIdentified")
		return
	}
	s.mu.Lock()
	s.identifies = append(s.identifies, d)
	s.mu.Unlock()
	if s.Password != "" {
		want := Auth(s.Password, "lM1GncleQOaCu9lT1yeUZhFYnqhsLLP1G5lAGo3ixaI=", "+IxH4CnCiqpX1rM9scsNynZzbOe4KhDeYcTNS3PDaeY=")
		if d["authentication"] != want {
			c.Close(4009, "Authentication failed.")
			return
		}
	}
	send(2, map[string]any{"negotiatedRpcVersion": 1})
	s.mu.Lock()
	events := append([]map[string]any(nil), s.events...)
	s.mu.Unlock()
	for _, e := range events {
		send(5, e)
	}
	for {
		op, d, ok := read()
		if !ok {
			return
		}
		switch op {
		case 3: // Reidentify
			s.mu.Lock()
			s.identifies = append(s.identifies, d)
			s.mu.Unlock()
			send(2, map[string]any{"negotiatedRpcVersion": 1})
		case 6:
			if out, ok := s.answer(d); ok {
				send(7, out)
			}
		case 8:
			s.mu.Lock()
			s.batches = append(s.batches, d)
			s.mu.Unlock()
			reqs, _ := d["requests"].([]any)
			halt, _ := d["haltOnFailure"].(bool)
			results := []any{}
			for _, r := range reqs {
				m, _ := r.(map[string]any)
				out, ok := s.answer(m)
				if !ok {
					continue
				}
				delete(out, "requestId")
				if id, ok := m["requestId"]; ok {
					out["requestId"] = id
				}
				results = append(results, out)
				if halt && !out["requestStatus"].(map[string]any)["result"].(bool) {
					break
				}
			}
			send(9, map[string]any{"requestId": d["requestId"], "results": results})
		}
	}
}

// answer runs the handler for one request; ok is false for NoReply.
func (s *Server) answer(d map[string]any) (map[string]any, bool) {
	typ, _ := d["requestType"].(string)
	data, _ := d["requestData"].(map[string]any)
	s.mu.Lock()
	s.requests = append(s.requests, Request{Type: typ, Data: data})
	h := s.handlers[typ]
	s.mu.Unlock()
	resp, code, comment := any(nil), 204, "Your request type is not valid."
	if h != nil {
		resp, code, comment = h(data)
	}
	if code < 0 {
		return nil, false
	}
	out := map[string]any{"requestType": typ, "requestId": d["requestId"],
		"requestStatus": map[string]any{"result": code == 100, "code": code, "comment": comment}}
	if resp != nil {
		out["responseData"] = resp
	}
	return out, true
}

func ok(v any) Handler { return func(map[string]any) (any, int, string) { return v, 100, "" } }

func defaults() map[string]Handler {
	scene := "Scene"
	var mu sync.Mutex
	return map[string]Handler{
		"GetVersion": ok(map[string]any{"obsVersion": "31.0.0", "obsWebSocketVersion": "5.6.0", "rpcVersion": 1,
			"availableRequests": AvailableRequests()}),
		"GetSceneList": func(map[string]any) (any, int, string) {
			mu.Lock()
			defer mu.Unlock()
			return map[string]any{"currentProgramSceneName": scene, "scenes": []map[string]any{
				{"sceneName": "Scene 2", "sceneIndex": 0}, {"sceneName": "Scene", "sceneIndex": 1}}}, 100, ""
		},
		"GetCurrentProgramScene": func(map[string]any) (any, int, string) {
			mu.Lock()
			defer mu.Unlock()
			return map[string]any{"sceneName": scene, "currentProgramSceneName": scene}, 100, ""
		},
		"SetCurrentProgramScene": func(d map[string]any) (any, int, string) {
			n, _ := d["sceneName"].(string)
			if n != "Scene" && n != "Scene 2" {
				return nil, 600, "No source was found by the name of `" + n + "`."
			}
			mu.Lock()
			scene = n
			mu.Unlock()
			return nil, 100, ""
		},
		"GetStreamStatus": ok(map[string]any{"outputActive": false, "outputTimecode": "00:00:00.000"}),
		"GetRecordStatus": ok(map[string]any{"outputActive": true, "outputPaused": false, "outputTimecode": "00:01:02.000"}),
		"GetStats":        ok(map[string]any{"activeFps": 60, "cpuUsage": 1.5}),
		"SetInputMute":    ok(nil),
		"SetInputVolume":  ok(nil),
		"GetSourceScreenshot": func(d map[string]any) (any, int, string) {
			if d["imageFormat"] == nil {
				return nil, 300, "Your request is missing the `imageFormat` field."
			}
			return map[string]any{"imageData": "data:image/png;base64," + base64.StdEncoding.EncodeToString(TinyPNG)}, 100, ""
		},
	}
}

// Context returns a context that is cancelled with the test.
func Context(t testing.TB) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return ctx
}
