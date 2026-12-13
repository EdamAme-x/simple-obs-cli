package usecase_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/release"
	"github.com/EdamAme-x/simple-obs-cli/internal/domain/updatecheck"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

func notifier(src *relSource) (*usecase.Notifier, *memCache, *clock) {
	ck := &clock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	c := newCache(ck.Now)
	return &usecase.Notifier{Releases: src, Cache: c, Now: ck.Now, Policy: updatecheck.DefaultPolicy, CheckTimeout: time.Second, Grace: time.Second}, c, ck
}

func TestNoticeLifecycle(t *testing.T) {
	src := &relSource{manifests: map[string]*release.Manifest{"": manifest("v1.1.0")}}
	n, c, ck := notifier(src)
	ctx := context.Background()

	p := n.Start(ctx, "v1.0.0", true)
	got, ok := p.Wait()
	if !ok || got.Latest != "v1.1.0" || got.Current != "v1.0.0" || p.Phase() != updatecheck.Fresh {
		t.Fatalf("%+v %v %s", got, ok, p.Phase())
	}
	var rec updatecheck.Record
	if err := json.Unmarshal(c.files["update-check.json"], &rec); err != nil || rec.Latest != "v1.1.0" {
		t.Fatal(string(c.files["update-check.json"]))
	}
	// Next run within the interval: no network, notice repeats.
	p = n.Start(ctx, "v1.0.0", true)
	if _, ok := p.Wait(); !ok || src.calls != 1 || p.Phase() != updatecheck.Fresh {
		t.Fatalf("calls=%d phase=%s", src.calls, p.Phase())
	}
	// Up to date: no notice.
	if _, ok := n.Start(ctx, "v1.1.0", true).Wait(); ok {
		t.Fatal("notice while up to date")
	}
	// Interval elapsed and the check fails: the last known latest still shows.
	ck.t = ck.t.Add(13 * time.Hour)
	src.err = errors.New("offline")
	p = n.Start(ctx, "v1.0.0", true)
	if _, ok := p.Wait(); !ok || p.Phase() != updatecheck.Failed || src.calls != 2 {
		t.Fatalf("phase=%s calls=%d", p.Phase(), src.calls)
	}
	// Within the backoff: no retry.
	ck.t = ck.t.Add(30 * time.Minute)
	if p = n.Start(ctx, "v1.0.0", true); p.Phase() != updatecheck.Failed || src.calls != 2 {
		t.Fatalf("phase=%s calls=%d", p.Phase(), src.calls)
	}
}

func TestNoticeDisabled(t *testing.T) {
	src := &relSource{manifests: map[string]*release.Manifest{"": manifest("v9.0.0")}}
	n, _, _ := notifier(src)
	for _, tc := range []struct {
		v       string
		enabled bool
	}{{"v1.0.0", false}, {"dev", true}, {"v0.0.0-20260101000000-abcdefabcdef", true}} {
		p := n.Start(context.Background(), tc.v, tc.enabled)
		if _, ok := p.Wait(); ok || p.Phase() != updatecheck.Disabled {
			t.Fatalf("%+v: %s", tc, p.Phase())
		}
	}
	if src.calls != 0 {
		t.Fatal("checked while disabled")
	}
}

func TestNoticeGracePeriod(t *testing.T) {
	src := &relSource{manifests: map[string]*release.Manifest{"": manifest("v1.1.0")}, delay: 300 * time.Millisecond}
	n, c, _ := notifier(src)
	n.Grace = 20 * time.Millisecond
	p := n.Start(context.Background(), "v1.0.0", true)
	if p.Phase() != updatecheck.Checking {
		t.Fatal(p.Phase())
	}
	start := time.Now()
	if _, ok := p.Wait(); ok || time.Since(start) > 200*time.Millisecond {
		t.Fatal("waited past the grace period or invented a notice")
	}
	// The check still completes and persists for the next run.
	deadline := time.Now().Add(3 * time.Second)
	for {
		c.mu.Lock()
		_, done := c.files["update-check.json"]
		c.mu.Unlock()
		if done {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("background check never persisted")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, ok := n.Start(context.Background(), "v1.0.0", true).Wait(); !ok {
		t.Fatal("notice missing on the next run")
	}
}

func TestNoticeCorruptState(t *testing.T) {
	src := &relSource{manifests: map[string]*release.Manifest{"": manifest("v1.1.0")}}
	n, c, ck := notifier(src)
	c.put("update-check.json", []byte("{garbage"), ck.t)
	if _, ok := n.Start(context.Background(), "v1.0.0", true).Wait(); !ok || src.calls != 1 {
		t.Fatal("corrupt state must be treated as never checked")
	}
}

// Spawn mode: Start never touches the network; the spawned CheckNow does,
// and the lease stops concurrent runs from spawning again.
func TestNoticeSpawn(t *testing.T) {
	src := &relSource{manifests: map[string]*release.Manifest{"": manifest("v1.1.0")}}
	n, _, ck := notifier(src)
	ctx := context.Background()
	spawned := 0
	n.Spawn = func() error { spawned++; return nil }

	p := n.Start(ctx, "v1.0.0", true)
	if _, ok := p.Wait(); ok || spawned != 1 || src.calls != 0 || p.Phase() != updatecheck.Checking {
		t.Fatalf("spawned=%d calls=%d phase=%s", spawned, src.calls, p.Phase())
	}
	// Within the lease: another run sees Checking and does not spawn.
	ck.t = ck.t.Add(10 * time.Second)
	if p = n.Start(ctx, "v1.0.0", true); spawned != 1 || p.Phase() != updatecheck.Checking {
		t.Fatalf("spawned=%d phase=%s", spawned, p.Phase())
	}
	// The background process runs the check and persists it.
	if err := n.CheckNow(ctx, "v1.0.0"); err != nil || src.calls != 1 {
		t.Fatalf("%v calls=%d", err, src.calls)
	}
	if got, ok := n.Start(ctx, "v1.0.0", true).Wait(); !ok || got.Latest != "v1.1.0" || spawned != 1 {
		t.Fatalf("%+v %v spawned=%d", got, ok, spawned)
	}
}

func TestNoticeSpawnLeaseExpires(t *testing.T) {
	src := &relSource{manifests: map[string]*release.Manifest{"": manifest("v1.1.0")}}
	n, _, ck := notifier(src)
	spawned := 0
	n.Spawn = func() error { spawned++; return nil }
	n.Start(context.Background(), "v1.0.0", true)
	// The spawned process died without saving: after the lease, check again.
	ck.t = ck.t.Add(updatecheck.DefaultPolicy.Lease + time.Second)
	n.Start(context.Background(), "v1.0.0", true)
	if spawned != 2 {
		t.Fatalf("spawned=%d", spawned)
	}
}

func TestNoticeSpawnFails(t *testing.T) {
	src := &relSource{manifests: map[string]*release.Manifest{"": manifest("v1.1.0")}}
	n, _, _ := notifier(src)
	n.Spawn = func() error { return errors.New("no exec") }
	if p := n.Start(context.Background(), "v1.0.0", true); p.Phase() != updatecheck.Failed {
		t.Fatalf("phase=%s", p.Phase())
	}
	// Failed backs off: no immediate retry.
	n.Spawn = func() error { t.Fatal("respawned within backoff"); return nil }
	n.Start(context.Background(), "v1.0.0", true)
}

func TestCheckNowDisabled(t *testing.T) {
	n, _, _ := notifier(&relSource{})
	if err := n.CheckNow(context.Background(), "dev"); err == nil {
		t.Fatal("checked a dev build")
	}
}
