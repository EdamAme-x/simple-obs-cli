package usecase

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
)

func call(ctx context.Context, obs OBS, typ string, data map[string]any, out any) error {
	res, err := obs.Call(ctx, typ, data)
	if err != nil {
		return err
	}
	if out == nil || len(res) == 0 {
		return nil
	}
	return json.Unmarshal(res, out)
}

// Status is a summary of OBS's state.
type Status struct {
	OBSVersion       string  `json:"obsVersion"`
	WebSocketVersion string  `json:"websocketVersion"`
	Scene            string  `json:"scene"`
	Streaming        bool    `json:"streaming"`
	StreamTimecode   string  `json:"streamTimecode"`
	Recording        bool    `json:"recording"`
	RecordPaused     bool    `json:"recordPaused"`
	RecordTimecode   string  `json:"recordTimecode"`
	FPS              float64 `json:"fps"`
	CPUUsage         float64 `json:"cpuUsage"`
}

// GetStatus collects the summary. The requests are independent, so they are
// sent at once: one network round trip instead of five.
func GetStatus(ctx context.Context, obs OBS) (Status, error) {
	var (
		ver   struct{ ObsVersion string }
		scene struct{ SceneName string }
		out   struct {
			OutputActive   bool
			OutputPaused   bool
			OutputTimecode string
		}
		rec   = out
		stats struct {
			ActiveFps float64
			CPUUsage  float64 `json:"cpuUsage"`
		}
	)
	err := callAll(ctx, obs, []pending{
		{"GetVersion", &ver}, {"GetCurrentProgramScene", &scene},
		{"GetStreamStatus", &out}, {"GetRecordStatus", &rec}, {"GetStats", &stats},
	})
	if err != nil {
		return Status{}, err
	}
	return Status{
		OBSVersion: ver.ObsVersion, WebSocketVersion: obs.ServerVersion(), Scene: scene.SceneName,
		Streaming: out.OutputActive, StreamTimecode: out.OutputTimecode,
		Recording: rec.OutputActive, RecordPaused: rec.OutputPaused, RecordTimecode: rec.OutputTimecode,
		FPS: stats.ActiveFps, CPUUsage: stats.CPUUsage,
	}, nil
}

type pending struct {
	typ string
	out any
}

// callAll sends independent requests concurrently and returns the first error
// in request order (so failures are reported deterministically).
func callAll(ctx context.Context, obs OBS, reqs []pending) error {
	errs := make([]error, len(reqs))
	var wg sync.WaitGroup
	for i, r := range reqs {
		wg.Go(func() { errs[i] = call(ctx, obs, r.typ, nil, r.out) })
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// SceneList lists scenes in the order the OBS UI shows them.
type SceneList struct {
	Current string   `json:"current"`
	Scenes  []string `json:"scenes"`
}

func ListScenes(ctx context.Context, obs OBS) (SceneList, error) {
	var l struct {
		CurrentProgramSceneName string
		Scenes                  []struct{ SceneName string }
	}
	if err := call(ctx, obs, "GetSceneList", nil, &l); err != nil {
		return SceneList{}, err
	}
	names := make([]string, len(l.Scenes))
	for i, s := range l.Scenes { // OBS lists scenes bottom-up
		names[len(l.Scenes)-1-i] = s.SceneName
	}
	return SceneList{Current: l.CurrentProgramSceneName, Scenes: names}, nil
}

func SwitchScene(ctx context.Context, obs OBS, name string) error {
	return call(ctx, obs, "SetCurrentProgramScene", map[string]any{"sceneName": name}, nil)
}

// CurrentScene returns the program scene's name.
func CurrentScene(ctx context.Context, obs OBS) (string, error) {
	var s struct{ SceneName string }
	err := call(ctx, obs, "GetCurrentProgramScene", nil, &s)
	return s.SceneName, err
}

// Screenshot captures a source (default: current program scene).
func Screenshot(ctx context.Context, obs OBS, source, format string, width int) ([]byte, error) {
	if source == "" {
		var err error
		if source, err = CurrentScene(ctx, obs); err != nil {
			return nil, err
		}
	}
	data := map[string]any{"sourceName": source, "imageFormat": format}
	if width > 0 {
		data["imageWidth"] = width
	}
	var img struct{ ImageData string }
	if err := call(ctx, obs, "GetSourceScreenshot", data, &img); err != nil {
		return nil, err
	}
	return DecodeImage(img.ImageData)
}

// DecodeImage decodes a base64 data URI (or bare base64) image.
func DecodeImage(dataURI string) ([]byte, error) {
	if dataURI == "" {
		return nil, errors.New("no image data in response")
	}
	b64 := dataURI
	if _, after, ok := strings.Cut(dataURI, ","); ok {
		b64 = after
	}
	b, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	return b, nil
}

// StreamEvents calls emit for every event accepted by keep until ctx ends or the connection drops.
func StreamEvents(ctx context.Context, obs OBS, keep func(string) bool, emit func(Event) error) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case e, ok := <-obs.Events():
			if !ok {
				return obs.Err()
			}
			if keep(e.Type) {
				if err := emit(e); err != nil {
					return err
				}
			}
		}
	}
}
