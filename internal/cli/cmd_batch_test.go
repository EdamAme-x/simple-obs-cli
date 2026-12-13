package cli_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBatchLines(t *testing.T) {
	x := newH(t)
	x.OBS.Handle("MyVendorThing", func(map[string]any) (any, int, string) { return nil, 100, "" })
	r := x.ok("batch", "get-version", "set-input-mute Mic true", `set-current-program-scene --scene-name "Scene 2"`, "call MyVendorThing a=1", "--json")
	res := decode[[]map[string]any](t, r.Out)
	if len(res) != 4 || res[0]["requestType"] != "GetVersion" || res[3]["requestType"] != "MyVendorThing" {
		t.Fatalf("%v", res)
	}
	b := x.OBS.Batches()
	if len(b) != 1 {
		t.Fatalf("%d batches", len(b))
	}
	reqs := b[0]["requests"].([]any)
	mute := reqs[1].(map[string]any)
	if mute["requestType"] != "SetInputMute" || mute["requestData"].(map[string]any)["inputMuted"] != true {
		t.Fatalf("%v", mute)
	}
	if reqs[2].(map[string]any)["requestData"].(map[string]any)["sceneName"] != "Scene 2" {
		t.Fatalf("%v", reqs[2])
	}
	if _, ok := b[0]["haltOnFailure"]; ok {
		t.Fatal("haltOnFailure sent without the flag")
	}
	if _, ok := b[0]["executionType"]; ok {
		t.Fatal("executionType sent without the flag")
	}
}

func TestBatchStdinFileAndOptions(t *testing.T) {
	x := newH(t)
	x.Stdin = "# start\nget-version\n\n  get-scene-list  \n"
	x.ok("batch", "--halt-on-failure", "--execution-type", "serial-frame", "-")
	b := x.OBS.Batches()[0]
	if len(b["requests"].([]any)) != 2 || b["haltOnFailure"] != true || b["executionType"] != float64(1) {
		t.Fatalf("%v", b)
	}
	file := filepath.Join(t.TempDir(), "intro.txt")
	if err := os.WriteFile(file, []byte("get-version\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	x.ok("batch", "--execution-type=2", "@"+file)
	if b := x.OBS.Batches()[1]; b["executionType"] != float64(2) || len(b["requests"].([]any)) != 1 {
		t.Fatalf("%v", b)
	}
	x.ok("batch", "--execution-type", "Parallel", "get-version")
	if b := x.OBS.Batches()[2]; b["executionType"] != float64(2) {
		t.Fatalf("%v", b)
	}
}

func TestBatchJSON(t *testing.T) {
	x := newH(t)
	x.OBS.Handle("VendorX", func(map[string]any) (any, int, string) { return nil, 100, "" })
	x.ok("batch", `[{"requestType":"get-version"},{"requestType":"VendorX","requestData":{"big":12345678901234567890,"s":"v"}}]`)
	reqs := x.OBS.Batches()[0]["requests"].([]any)
	if reqs[0].(map[string]any)["requestType"] != "GetVersion" || reqs[1].(map[string]any)["requestType"] != "VendorX" {
		t.Fatalf("%v", reqs)
	}
	if d := reqs[1].(map[string]any)["requestData"].(map[string]any); d["s"] != "v" || d["big"] != 1.2345678901234567e19 {
		t.Fatalf("%v", d)
	}
	x.Stdin = `{"requests":[{"requestType":"GetVersion","requestId":"mine"}],"haltOnFailure":true,"executionType":0}`
	r := x.ok("batch", "-", "--json")
	if res := decode[[]map[string]any](t, r.Out); res[0]["requestId"] != "mine" {
		t.Fatalf("%v", res)
	}
	if b := x.OBS.Batches()[1]; b["haltOnFailure"] != true || b["executionType"] != float64(0) {
		t.Fatalf("%v", b)
	}
}

func TestBatchFailure(t *testing.T) {
	x := newH(t)
	r := x.fail(4, "batch", "--halt-on-failure", "get-version", "set-current-program-scene nope", "get-stats", "--json")
	res := decode[[]map[string]any](t, r.Out)
	if len(res) != 2 {
		t.Fatalf("halt: %v", res)
	}
	e := jsonLines(t, r.Err)[0]["error"].(map[string]any)
	if e["kind"] != "rejected" || e["index"] != float64(1) || e["requestType"] != "SetCurrentProgramScene" || e["obsCode"] != float64(600) {
		t.Fatal(e)
	}
	if r := x.fail(4, "batch", "set-current-program-scene nope"); !strings.Contains(r.Err, "request 1 (SetCurrentProgramScene) failed (code 600)") {
		t.Fatal(r.Err)
	}
}

func TestBatchUsage(t *testing.T) {
	x := newH(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"batch"}, "usage: obs-cli batch"},
		{[]string{"batch", "--halt-on-failure"}, "usage: obs-cli batch"},
		{[]string{"batch", "get-version", "--execution-type"}, "needs a value"},
		{[]string{"batch", "--execution-type", "sideways", "get-version"}, "one of: None, SerialRealtime, SerialFrame, Parallel"},
		{[]string{"batch", `get-version "unclosed`}, "Unterminated"},
		{[]string{"batch", "set-input-mute --nope 1"}, "unknown argument --nope"},
		{[]string{"batch", "a\nset-input-mute --nope 1"}, "line 2:"},
		{[]string{"batch", "# only a comment"}, "no requests"},
		{[]string{"batch", "[{}]"}, "has no requestType"},
		{[]string{"batch", "[1]"}, "invalid batch JSON"},
	} {
		if r := x.fail(2, c.args...); !strings.Contains(r.Err, c.want) {
			t.Errorf("%q: %s", c.args, r.Err)
		}
	}
	if r := x.fail(1, "batch", "@"+filepath.Join(t.TempDir(), "missing")); !strings.Contains(r.Err, "missing") {
		t.Error(r.Err)
	}
	if len(x.OBS.Batches()) != 0 {
		t.Fatal("sent an invalid batch")
	}
}

func TestRaw(t *testing.T) {
	x := newH(t)
	r := x.ok("raw", `{"op":6,"d":{"requestType":"GetVersion"}}`, "--json")
	m := decode[map[string]any](t, r.Out)
	if m["op"] != float64(7) || m["d"].(map[string]any)["requestId"] == "" {
		t.Fatalf("%v", m)
	}
	r = x.ok("raw", "8", `{"requestId":"b1","requests":[{"requestType":"GetVersion"}]}`, "--json")
	if m := decode[map[string]any](t, r.Out); m["op"] != float64(9) || m["d"].(map[string]any)["requestId"] != "b1" {
		t.Fatalf("%v", m)
	}
	x.Stdin = `{"op":3,"d":{"eventSubscriptions":65536}}`
	r = x.ok("raw", "-", "--json")
	if m := decode[map[string]any](t, r.Out); m["op"] != float64(2) {
		t.Fatalf("%v", m)
	}
	ids := x.OBS.Identifies()
	if ids[len(ids)-1]["eventSubscriptions"] != float64(65536) {
		t.Fatalf("%v", ids)
	}
	if r := x.ok("raw", "5", `{}`); r.Out != "" { // no reply expected
		t.Fatal(r.Out)
	}
	// Failures still print the reply.
	r = x.fail(4, "raw", "6", `{"requestType":"Nope"}`)
	if !strings.Contains(r.Out, `"code": 204`) || !strings.Contains(r.Err, "failed (code 204)") {
		t.Fatalf("%+v", r)
	}
	r = x.fail(4, "raw", "8", `{"requests":[{"requestType":"GetVersion"},{"requestType":"Nope"}]}`)
	if !strings.Contains(r.Err, "request 2 (Nope)") {
		t.Fatal(r.Err)
	}
	for _, args := range [][]string{{"raw"}, {"raw", "x"}, {"raw", "[1]"}, {"raw", "six", "{}"}, {"raw", "6", "{"}, {"raw", "1", "2", "3"}, {"raw", `{"d":{}}`}} {
		x.fail(2, args...)
	}
}

func TestEventsHighVolume(t *testing.T) {
	x := newH(t)
	x.OBS.Event("InputVolumeMeters", map[string]any{"inputs": []any{}})
	runEvents := func(args ...string) string {
		var out, errb bytes.Buffer
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan int)
		go func() { done <- x.app(&out, &errb).Main(ctx, append([]string{"events"}, args...)) }()
		time.Sleep(300 * time.Millisecond)
		cancel()
		if code := <-done; code != 0 {
			t.Fatalf("exit %d: %s", code, errb.String())
		}
		return out.String()
	}
	last := func() any { ids := x.OBS.Identifies(); return ids[len(ids)-1]["eventSubscriptions"] }

	if out := runEvents("input-volume-meters"); !strings.Contains(out, "InputVolumeMeters") {
		t.Fatal(out)
	}
	if got := last(); got != float64(0xFFF|1<<16) { // Reidentify with All | InputVolumeMeters
		t.Fatalf("subscriptions %v", got)
	}
	runEvents("--subscriptions", "scenes,0x10000")
	if got := last(); got != float64(1<<2|1<<16) {
		t.Fatalf("subscriptions %v", got)
	}
	runEvents("--subscriptions=all,input-show-state-changed")
	if got := last(); got != float64(0xFFF|1<<18) {
		t.Fatalf("subscriptions %v", got)
	}
	// Ordinary names keep the default subscription (no Reidentify).
	n := len(x.OBS.Identifies())
	runEvents("SceneCreated")
	if ids := x.OBS.Identifies(); len(ids) != n+1 || ids[n]["eventSubscriptions"] != float64(0xFFF) {
		t.Fatalf("%v", ids[n:])
	}
	if r := x.fail(2, "events", "--subscriptions", "everything"); !strings.Contains(r.Err, "one of: None, General") {
		t.Fatal(r.Err)
	}
	x.fail(2, "events", "--subscriptions")
}

// Without a protocol description, names cannot be looked up: numbers still work.
func TestBatchAndEventsOffline(t *testing.T) {
	x := newH(t)
	x.Protocol = nil
	if r := x.fail(2, "batch", "--execution-type", "parallel", "get-version"); !strings.Contains(r.Err, "give a number") {
		t.Fatal(r.Err)
	}
	x.ok("batch", "--execution-type", "2", "GetVersion")
	if r := x.fail(2, "events", "--subscriptions", "all"); !strings.Contains(r.Err, "give a number") {
		t.Fatal(r.Err)
	}
	var out, errb bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if code := x.app(&out, &errb).Main(ctx, []string{"events", "--subscriptions", "4,", "InputVolumeMeters"}); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if ids := x.OBS.Identifies(); ids[len(ids)-1]["eventSubscriptions"] != float64(4) {
		t.Fatalf("%v", ids)
	}
	if r := x.fail(2, "raw", "-"); !strings.Contains(r.Err, "invalid message") { // empty stdin
		t.Fatal(r.Err)
	}
}
