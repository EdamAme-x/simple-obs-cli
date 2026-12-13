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
