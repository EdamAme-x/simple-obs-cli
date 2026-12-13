package usecase_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

func TestStatus(t *testing.T) {
	_, obs := dialObs(t)
	s, err := usecase.GetStatus(context.Background(), obs)
	if err != nil {
		t.Fatal(err)
	}
	want := usecase.Status{OBSVersion: "31.0.0", WebSocketVersion: "5.6.0", Scene: "Scene", RecordTimecode: "00:01:02.000",
		StreamTimecode: "00:00:00.000", Recording: true, FPS: 60, CPUUsage: 1.5}
	if s != want {
		t.Fatalf("%+v", s)
	}
	f := &fakeOBS{errs: map[string]error{"GetVersion": errors.New("x")}}
	if _, err := usecase.GetStatus(context.Background(), &lockedOBS{f: f}); err == nil {
		t.Fatal("error lost")
	}
}

func TestScenes(t *testing.T) {
	srv, obs := dialObs(t)
	ctx := context.Background()
	l, err := usecase.ListScenes(ctx, obs)
	if err != nil || l.Current != "Scene" || l.Scenes[0] != "Scene" || l.Scenes[1] != "Scene 2" {
		t.Fatalf("UI order: %+v %v", l, err)
	}
	if err := usecase.SwitchScene(ctx, obs, "Scene 2"); err != nil {
		t.Fatal(err)
	}
	if cur, _ := usecase.CurrentScene(ctx, obs); cur != "Scene 2" {
		t.Fatal(cur)
	}
	if err := usecase.SwitchScene(ctx, obs, "missing"); err == nil {
		t.Fatal("switched to a missing scene")
	}
	srv.Handle("GetSceneList", func(map[string]any) (any, int, string) { return nil, 500, "boom" })
	if _, err := usecase.ListScenes(ctx, obs); err == nil {
		t.Fatal("error lost")
	}
}

func TestScreenshot(t *testing.T) {
	srv, obs := dialObs(t)
	ctx := context.Background()
	b, err := usecase.Screenshot(ctx, obs, "", "png", 320)
	if err != nil || !bytes.Equal(b, obstest.TinyPNG) {
		t.Fatal(err)
	}
	r := srv.Requests()
	last := r[len(r)-1].Data
	if last["sourceName"] != "Scene" || last["imageWidth"] != float64(320) || last["imageFormat"] != "png" {
		t.Fatalf("%+v", last)
	}
	if _, err := usecase.Screenshot(ctx, obs, "Cam", "jpg", 0); err != nil {
		t.Fatal(err)
	}
	if _, ok := srv.Requests()[len(srv.Requests())-1].Data["imageWidth"]; ok {
		t.Fatal("width sent when 0")
	}
	srv.Handle("GetCurrentProgramScene", func(map[string]any) (any, int, string) { return nil, 500, "x" })
	if _, err := usecase.Screenshot(ctx, obs, "", "png", 0); err == nil {
		t.Fatal("error lost")
	}
	srv.Handle("GetSourceScreenshot", func(map[string]any) (any, int, string) { return nil, 600, "no source" })
	if _, err := usecase.Screenshot(ctx, obs, "x", "png", 0); err == nil {
		t.Fatal("error lost")
	}
}

func TestDecodeImage(t *testing.T) {
	if b, err := usecase.DecodeImage("aGk="); err != nil || string(b) != "hi" {
		t.Fatal(err)
	}
	if b, err := usecase.DecodeImage("data:image/png;base64,aGk="); err != nil || string(b) != "hi" {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "data:x,!!!"} {
		if _, err := usecase.DecodeImage(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestStreamEvents(t *testing.T) {
	f := &fakeOBS{events: make(chan usecase.Event, 3), err: errors.New("closed")}
	f.events <- usecase.Event{Type: "A"}
	f.events <- usecase.Event{Type: "B"}
	close(f.events)
	var got []string
	err := usecase.StreamEvents(context.Background(), f, func(s string) bool { return s == "B" }, func(e usecase.Event) error {
		got = append(got, e.Type)
		return nil
	})
	if err == nil || len(got) != 1 || got[0] != "B" {
		t.Fatalf("%v %v", got, err)
	}
	// emit errors stop the stream.
	f = &fakeOBS{events: make(chan usecase.Event, 1)}
	f.events <- usecase.Event{Type: "A"}
	want := errors.New("pipe closed")
	if err := usecase.StreamEvents(context.Background(), f, func(string) bool { return true }, func(usecase.Event) error { return want }); !errors.Is(err, want) {
		t.Fatal(err)
	}
	// Cancellation ends cleanly.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := usecase.StreamEvents(ctx, &fakeOBS{events: make(chan usecase.Event)}, nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestConnectErrorWithoutHint(t *testing.T) {
	e := &usecase.ConnectError{Err: errors.New("x")}
	if e.Error() != "x" {
		t.Fatal(e.Error())
	}
}

// slowOBS answers every request after a delay, like a remote OBS.
type slowOBS struct {
	fakeOBS
	delay time.Duration
}

func (s *slowOBS) Call(ctx context.Context, t string, d map[string]any) (json.RawMessage, error) {
	time.Sleep(s.delay)
	return json.RawMessage(`{}`), nil
}

// status costs one round trip, not five.
func TestStatusIsConcurrent(t *testing.T) {
	o := &slowOBS{delay: 100 * time.Millisecond}
	start := time.Now()
	if _, err := usecase.GetStatus(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 300*time.Millisecond {
		t.Fatalf("took %v; requests were sent one after another", d)
	}
}

// The first failing request (in request order) is reported.
func TestStatusErrorOrder(t *testing.T) {
	f := &fakeOBS{errs: map[string]error{"GetStats": errors.New("stats"), "GetStreamStatus": errors.New("stream")}}
	_, err := usecase.GetStatus(context.Background(), &lockedOBS{f: f})
	if err == nil || err.Error() != "stream" {
		t.Fatal(err)
	}
}

// lockedOBS serializes calls into a fakeOBS (which is not concurrency-safe).
type lockedOBS struct {
	fakeOBS
	mu sync.Mutex
	f  *fakeOBS
}

func (l *lockedOBS) Call(ctx context.Context, t string, d map[string]any) (json.RawMessage, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.f.Call(ctx, t, d)
}
