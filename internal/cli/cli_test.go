package cli

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
	"github.com/EdamAme-x/simple-obs-cli/internal/spec"
)

// env isolates config lookup: no user config, no OBS settings, no OBS_* vars.
func env(t *testing.T) string {
	home := t.TempDir()
	for k, v := range map[string]string{
		"HOME": home, "USERPROFILE": home, "XDG_CONFIG_HOME": filepath.Join(home, ".config"),
		"AppData": filepath.Join(home, "AppData"), "OBS_URL": "", "OBS_PASSWORD": "", "OBS_TIMEOUT": "",
		"OBS_CLI_CONFIG": "", "OBS_CLI_DIST_URL": "",
	} {
		t.Setenv(k, v)
	}
	return home
}

type result struct {
	code           int
	stdout, stderr string
}

func runApp(t *testing.T, stdin string, args ...string) result {
	t.Helper()
	var out, errb bytes.Buffer
	app := &App{Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errb, Version: "v1.0.0", Platform: "test_arch"}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	code := app.Main(ctx, args)
	return result{code, out.String(), errb.String()}
}

func mustRun(t *testing.T, args ...string) string {
	t.Helper()
	r := runApp(t, "", args...)
	if r.code != 0 {
		t.Fatalf("%v: exit %d: %s", args, r.code, r.stderr)
	}
	return r.stdout
}

func fake(t *testing.T, pw string) *obstest.Server {
	env(t)
	s := obstest.New(t, pw)
	t.Setenv("OBS_URL", s.URL)
	t.Setenv("OBS_PASSWORD", pw)
	return s
}

func TestRequestOutput(t *testing.T) {
	fake(t, "secret")
	out := mustRun(t, "get-version")
	if !strings.Contains(out, "\n  \"obsVersion\": \"31.0.0\"") {
		t.Errorf("pretty output: %s", out)
	}
	if out := mustRun(t, "GetVersion", "--compact"); !strings.HasPrefix(out, `{"obsVersion":"31.0.0"`) || strings.Count(out, "\n") != 1 {
		t.Errorf("compact output: %q", out)
	}
	if out := mustRun(t, "set-input-mute", "Mic", "true"); out != "" {
		t.Errorf("empty response printed %q", out)
	}
}

func TestRequestData(t *testing.T) {
	s := fake(t, "")
	mustRun(t, "set-input-volume", "inputName=Mic", "inputVolumeDb=-6")
	r := s.Requests()[0]
	if r.Type != "SetInputVolume" || r.Data["inputVolumeDb"] != float64(-6) {
		t.Errorf("%+v", r)
	}
	if res := runApp(t, `{"inputName":"Mic","inputMuted":true}`, "set-input-mute", "-"); res.code != 0 {
		t.Fatal(res.stderr)
	}
	if r := s.Requests()[1]; r.Data["inputMuted"] != true {
		t.Errorf("stdin data %+v", r)
	}
}

func TestRequestErrors(t *testing.T) {
	fake(t, "")
	cases := []struct {
		args []string
		code int
		want string
	}{
		{[]string{"set-current-program-scene", "Nope"}, 1, "code 600"},
		{[]string{"set-input-mute", "inputMutd=1"}, 2, "unknown argument"},
		{[]string{"get-sene-list"}, 2, `unknown command "get-sene-list"`},
		{[]string{"scenelist"}, 2, "did you mean: get-scene-list"},
		{[]string{"call"}, 2, "usage"},
		{[]string{"call", "VendorThing", "a=1"}, 1, "VendorThing failed (code 204)"},
		{[]string{"--url"}, 2, "needs a value"},
		{[]string{"help", "zzzz"}, 2, "no help"},
		{[]string{"config", "bogus"}, 2, "usage"},
	}
	for _, c := range cases {
		r := runApp(t, "", c.args...)
		if r.code != c.code || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: exit %d stderr %q; want exit %d with %q", c.args, r.code, r.stderr, c.code, c.want)
		}
	}
}

func TestCallKnownRequest(t *testing.T) {
	s := fake(t, "")
	mustRun(t, "call", "set-input-mute", "inputName=Mic", "inputMuted=true")
	if r := s.Requests()[0]; r.Type != "SetInputMute" || r.Data["inputMuted"] != true {
		t.Errorf("%+v", r)
	}
}

func TestConnectErrors(t *testing.T) {
	env(t)
	t.Setenv("OBS_URL", "ws://127.0.0.1:1")
	r := runApp(t, "", "get-version")
	if r.code != 1 || !strings.Contains(r.stderr, "hint: is OBS running") {
		t.Errorf("%+v", r)
	}
	s := obstest.New(t, "pw")
	t.Setenv("OBS_URL", s.URL)
	if r := runApp(t, "", "get-version"); !strings.Contains(r.stderr, "requires a password") {
		t.Errorf("%+v", r)
	}
	if r := runApp(t, "", "--password", "bad", "get-version"); !strings.Contains(r.stderr, "wrong password") {
		t.Errorf("%+v", r)
	}
	if r := runApp(t, "", "--timeout", "nope", "get-version"); !strings.Contains(r.stderr, "timeout") {
		t.Errorf("%+v", r)
	}
}

func TestRequestTimeout(t *testing.T) {
	s := fake(t, "")
	s.Handle("GetStats", obstest.NoReply)
	start := time.Now()
	r := runApp(t, "", "--timeout", "100ms", "get-stats")
	if r.code != 1 || !strings.Contains(r.stderr, "deadline exceeded") || time.Since(start) > 5*time.Second {
		t.Errorf("%+v after %s", r, time.Since(start))
	}
}

func TestStatus(t *testing.T) {
	fake(t, "")
	out := mustRun(t, "status", "--compact")
	for _, want := range []string{`"obsVersion":"31.0.0"`, `"scene":"Scene"`, `"recording":true`, `"streaming":false`, `"fps":60`, `"websocketVersion":"5.6.0"`} {
		if !strings.Contains(out, want) {
			t.Errorf("status missing %s: %s", want, out)
		}
	}
	s := fake(t, "")
	s.Handle("GetStats", func(map[string]any) (any, int, string) { return nil, 500, "boom" })
	if r := runApp(t, "", "status"); r.code != 1 || !strings.Contains(r.stderr, "boom") {
		t.Errorf("%+v", r)
	}
}

func TestScene(t *testing.T) {
	fake(t, "")
	if out := mustRun(t, "scene", "--compact"); out != `{"current":"Scene","scenes":["Scene","Scene 2"]}`+"\n" {
		t.Errorf("list: %s", out)
	}
	mustRun(t, "scene", "Scene", "2")
	if out := mustRun(t, "scene", "--compact"); !strings.Contains(out, `"current":"Scene 2"`) {
		t.Errorf("after switch: %s", out)
	}
	if r := runApp(t, "", "scene", "Missing"); r.code != 1 {
		t.Errorf("%+v", r)
	}
}

func TestShot(t *testing.T) {
	s := fake(t, "")
	dir := t.TempDir()
	file := filepath.Join(dir, "a.jpg")
	out := mustRun(t, "shot", file)
	if strings.TrimSpace(out) != file {
		t.Errorf("printed %q", out)
	}
	if b, _ := os.ReadFile(file); !bytes.Equal(b, obstest.TinyPNG) {
		t.Error("image content mismatch")
	}
	r := s.Requests()
	last := r[len(r)-1]
	if last.Data["sourceName"] != "Scene" || last.Data["imageFormat"] != "jpg" {
		t.Errorf("%+v", last)
	}
	mustRun(t, "shot", filepath.Join(dir, "noext"), "My", "Cam")
	r = s.Requests()
	if last := r[len(r)-1]; last.Data["sourceName"] != "My Cam" || last.Data["imageFormat"] != "png" {
		t.Errorf("%+v", last)
	}
	t.Chdir(dir)
	mustRun(t, "shot")
	if _, err := os.Stat(filepath.Join(dir, "screenshot.png")); err != nil {
		t.Error(err)
	}
}

func TestOutputFile(t *testing.T) {
	fake(t, "")
	dir := t.TempDir()
	img := filepath.Join(dir, "x.png")
	mustRun(t, "get-source-screenshot", "sourceName=Scene", "imageFormat=png", "-o", img)
	if b, _ := os.ReadFile(img); !bytes.Equal(b, obstest.TinyPNG) {
		t.Error("image not decoded")
	}
	js := filepath.Join(dir, "v.json")
	mustRun(t, "get-version", "-o", js)
	if b, _ := os.ReadFile(js); !strings.Contains(string(b), "31.0.0") {
		t.Errorf("json file: %s", b)
	}
}

// lineWriter cancels the context after n lines.
type lineWriter struct {
	mu     sync.Mutex
	buf    bytes.Buffer
	n      int
	cancel func()
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(p)
	if strings.Count(w.buf.String(), "\n") >= w.n {
		w.cancel()
	}
	return len(p), nil
}

func TestEvents(t *testing.T) {
	s := fake(t, "")
	s.Event("InputMuteStateChanged", map[string]any{"inputName": "Mic"})
	s.Event("CurrentProgramSceneChanged", map[string]any{"sceneName": "Scene 2"})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	w := &lineWriter{n: 1, cancel: cancel}
	app := &App{Stdout: w, Stderr: io.Discard}
	if err := app.Run(ctx, []string{"events", "current-program-scene-changed"}); err != nil {
		t.Fatal(err)
	}
	if got := w.buf.String(); got != `{"eventData":{"sceneName":"Scene 2"},"eventType":"CurrentProgramSceneChanged"}`+"\n" {
		t.Errorf("events: %q", got)
	}
	if ctx.Err() == context.DeadlineExceeded {
		t.Error("timed out")
	}
}

func TestEventsDisconnect(t *testing.T) {
	s := fake(t, "")
	go func() {
		for len(s.Identifies()) == 0 {
			time.Sleep(time.Millisecond)
		}
		s.DropAll()
	}()
	if r := runApp(t, "", "events"); r.code != 1 {
		t.Errorf("%+v", r)
	}
}

func TestHelp(t *testing.T) {
	env(t)
	top := mustRun(t)
	if top != mustRun(t, "help") || !strings.Contains(top, "obs-cli update") {
		t.Error("usage")
	}
	for _, r := range spec.Requests {
		if !strings.Contains(top, spec.Kebab(r.Type)) {
			t.Errorf("usage misses %s", r.Type)
		}
	}
	if out := mustRun(t, "help", "set-input-mute"); !strings.Contains(out, "inputMuted") {
		t.Error(out)
	}
	if out := mustRun(t, "set-input-mute", "--help"); !strings.Contains(out, "Arguments:") {
		t.Error(out)
	}
	if out := mustRun(t, "help", "ai"); !strings.HasPrefix(out, "# obs-cli reference") || !strings.Contains(out, "- get-scene-list ") {
		t.Error("help ai")
	}
	if out := mustRun(t, "help", "events"); !strings.Contains(out, "CurrentProgramSceneChanged") {
		t.Error("help events")
	}
	if out := mustRun(t, "help", "SceneCreated"); !strings.Contains(out, "subscription: Scenes") {
		t.Error(out)
	}
	if out := mustRun(t, "help", "record"); !strings.Contains(out, "start-record") {
		t.Error(out)
	}
	if out := mustRun(t, "help", "screenshot"); !strings.Contains(out, "get-source-screenshot") {
		t.Error(out)
	}
	if out := mustRun(t, "version"); out != "v1.0.0\n" {
		t.Error(out)
	}
}
