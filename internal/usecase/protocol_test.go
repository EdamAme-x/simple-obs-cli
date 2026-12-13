package usecase_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

func svc(src *protoSource) (*usecase.ProtocolService, *memCache, *clock) {
	ck := &clock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	c := newCache(ck.Now)
	return &usecase.ProtocolService{Source: src, Cache: c, Now: ck.Now, LatestTTL: 24 * time.Hour, FetchTimeout: time.Second}, c, ck
}

func TestLoadVersionDownloadsOnceThenCaches(t *testing.T) {
	src := &protoSource{data: map[string][]byte{"v5.6.0": obstest.ProtocolJSON}}
	s, c, _ := svc(src)
	p, info := s.Load(context.Background(), "5.6.0")
	if p == nil || info.Origin != "download" || info.Version != "v5.6.0" {
		t.Fatalf("%+v", info)
	}
	if _, ok := c.files["protocol/v5.6.0.bin"]; !ok {
		t.Fatal("not cached")
	}
	_, info = s.Load(context.Background(), "v5.6.0")
	if info.Origin != "cache" || len(src.calls) != 1 {
		t.Fatalf("%+v %v", info, src.calls)
	}
}

func TestLoadUnknownVersionFallsBackToLatest(t *testing.T) {
	src := &protoSource{data: map[string][]byte{"": obstest.ProtocolJSON}}
	s, _, _ := svc(src)
	p, info := s.Load(context.Background(), "5.99.0")
	if p == nil || info.Version != "latest" || info.Origin != "download" {
		t.Fatalf("%+v", info)
	}
	// A non-semver version goes straight to latest (from cache now).
	if _, info = s.Load(context.Background(), "garbage"); info.Origin != "cache" {
		t.Fatalf("%+v", info)
	}
}

func TestLatestTTLAndStaleFallback(t *testing.T) {
	src := &protoSource{data: map[string][]byte{"": obstest.ProtocolJSON}}
	s, _, ck := svc(src)
	ctx := context.Background()
	s.Load(ctx, "")
	ck.t = ck.t.Add(23 * time.Hour)
	if _, info := s.Load(ctx, ""); info.Origin != "cache" {
		t.Fatalf("%+v", info)
	}
	ck.t = ck.t.Add(2 * time.Hour)
	if _, info := s.Load(ctx, ""); info.Origin != "download" {
		t.Fatalf("%+v", info)
	}
	ck.t = ck.t.Add(48 * time.Hour)
	src.err = errors.New("offline")
	p, info := s.Load(ctx, "")
	if p == nil || info.Origin != "stale cache" || info.Err == nil {
		t.Fatalf("%+v", info)
	}
	// Clock moved backwards: the cache is not trusted as fresh.
	ck.t = ck.t.Add(-1000 * time.Hour)
	if _, info := s.Load(ctx, ""); info.Origin != "stale cache" {
		t.Fatalf("%+v", info)
	}
}

func TestLoadNothingAvailable(t *testing.T) {
	src := &protoSource{err: errors.New("offline")}
	s, c, _ := svc(src)
	if p, info := s.Load(context.Background(), ""); p != nil || info.Origin != "none" || info.Err == nil {
		t.Fatalf("%+v", info)
	}
	// Invalid upstream data is neither used nor cached.
	src.err, src.data = nil, map[string][]byte{"": []byte(`{"requests":[]}`)}
	if p, info := s.Load(context.Background(), ""); p != nil || info.Origin != "none" {
		t.Fatalf("%+v", info)
	}
	if len(c.files) != 0 {
		t.Fatal("invalid data cached")
	}
	// Corrupt cache entries are ignored.
	c.put("protocol/latest.bin", []byte("{"), time.Now())
	if p, _ := s.Load(context.Background(), ""); p != nil {
		t.Fatal("corrupt cache used")
	}
}

func TestLoadWithoutSourceOrCache(t *testing.T) {
	s := &usecase.ProtocolService{Now: time.Now, LatestTTL: time.Hour}
	if p, info := s.Load(context.Background(), "5.6.0"); p != nil || info.Origin != "none" {
		t.Fatalf("%+v", info)
	}
	if _, ok := s.LastServer(); ok {
		t.Fatal("server info without cache")
	}
}

func TestCacheWriteFailureIsHarmless(t *testing.T) {
	src := &protoSource{data: map[string][]byte{"": obstest.ProtocolJSON}}
	s, c, _ := svc(src)
	c.fail = true
	if p, info := s.Load(context.Background(), ""); p == nil || info.Origin != "download" {
		t.Fatalf("%+v", info)
	}
}

func TestFetchTimeout(t *testing.T) {
	src := &protoSource{data: map[string][]byte{"": obstest.ProtocolJSON}, delay: time.Second}
	s, _, _ := svc(src)
	s.FetchTimeout = 50 * time.Millisecond
	start := time.Now()
	if p, _ := s.Load(context.Background(), ""); p != nil {
		t.Fatal("slow source used")
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatal("timeout not applied")
	}
}

func TestWarm(t *testing.T) {
	src := &protoSource{data: map[string][]byte{"v5.6.0": obstest.ProtocolJSON}}
	s, c, ck := svc(src)
	obs := &fakeOBS{version: "5.6.0", replies: map[string]string{"GetVersion": `{"obsVersion":"31.0.0","obsWebSocketVersion":"5.6.0","availableRequests":["GetVersion","VendorThing"]}`}}
	ss := s.Warm(context.Background(), obs, nil)
	if ss.Protocol() == nil || ss.Info().Origin != "download" || ss.Server.OBSVersion != "31.0.0" || len(ss.Server.AvailableRequests) != 2 || ss.OBS != obs {
		t.Fatalf("%+v", ss)
	}
	var si usecase.ServerInfo
	if err := json.Unmarshal(c.files["server.json"], &si); err != nil || !si.SeenAt.Equal(ck.t) {
		t.Fatalf("%s", c.files["server.json"])
	}
	// Same server within the TTL: no GetVersion.
	ss = s.Warm(context.Background(), obs, nil)
	if len(obs.calls) != 1 || ss.Info().Origin != "cache" {
		t.Fatalf("%v %+v", obs.calls, ss.Info())
	}
	// After the TTL it refreshes.
	ck.t = ck.t.Add(usecase.ServerInfoTTL + time.Minute)
	s.Warm(context.Background(), obs, nil)
	if len(obs.calls) != 2 {
		t.Fatal(obs.calls)
	}
	// A different server version refreshes too, and a failing GetVersion is tolerated.
	obs2 := &fakeOBS{version: "5.7.0", errs: map[string]error{"GetVersion": errors.New("x")}}
	ss = s.Warm(context.Background(), obs2, nil)
	if ss.Server.WebSocketVersion != "5.7.0" || len(obs2.calls) != 1 {
		t.Fatalf("%+v", ss.Server)
	}
	// GetVersion without obsWebSocketVersion uses the hello version.
	obs3 := &fakeOBS{version: "5.8.0", replies: map[string]string{"GetVersion": `{"obsVersion":"32"}`}}
	if ss = s.Warm(context.Background(), obs3, nil); ss.Server.WebSocketVersion != "5.8.0" {
		t.Fatalf("%+v", ss.Server)
	}
	if last, ok := s.LastServer(); !ok || last.WebSocketVersion != "5.8.0" {
		t.Fatalf("%+v", last)
	}
	c.put("server.json", []byte("{"), ck.t)
	if _, ok := s.LastServer(); ok {
		t.Fatal("corrupt server info accepted")
	}
}

func TestSessionLoadsProtocolLazily(t *testing.T) {
	src := &protoSource{data: map[string][]byte{"v5.6.0": obstest.ProtocolJSON}}
	s, _, _ := svc(src)
	obs := &fakeOBS{version: "5.6.0", replies: map[string]string{"GetVersion": `{"obsWebSocketVersion":"5.6.0","availableRequests":["GetVersion","VendorThing"]}`}}
	ss := s.Warm(context.Background(), obs, nil)
	// Names the server lists resolve without the description.
	if r := ss.Resolve("vendor-thing", false); r.Type != "VendorThing" || r.Spec != nil {
		t.Fatalf("%+v", r)
	}
	if r := ss.Resolve("get_version", false); r.Type != "GetVersion" {
		t.Fatalf("%+v", r)
	}
	if len(src.calls) != 0 {
		t.Fatal("description loaded although not needed")
	}
	// Typed arguments need it; it is loaded once.
	if r := ss.Resolve("set-input-mute", true); r.Spec == nil {
		t.Fatalf("%+v", r)
	}
	ss.Protocol()
	ss.Info()
	if len(src.calls) != 1 {
		t.Fatalf("loaded %d times", len(src.calls))
	}
}

func TestPrefetch(t *testing.T) {
	src := &protoSource{data: map[string][]byte{"v5.6.0": obstest.ProtocolJSON, "v5.7.0": obstest.ProtocolJSON}}
	s, _, _ := svc(src)
	obs := &fakeOBS{version: "5.6.0", replies: map[string]string{"GetVersion": `{"obsWebSocketVersion":"5.6.0"}`}}
	// The prefetched version matches the server: reused.
	pre := s.Prefetch(context.Background(), "5.6.0")
	ss := s.Warm(context.Background(), obs, pre)
	if ss.Protocol() == nil || len(src.calls) != 1 {
		t.Fatalf("calls %v", src.calls)
	}
	// The server changed since: the right version is loaded instead.
	src.calls = nil
	pre = s.Prefetch(context.Background(), "5.7.0")
	ss = s.Warm(context.Background(), obs, pre)
	if ss.Protocol() == nil || ss.Info().Version != "v5.6.0" {
		t.Fatalf("%+v", ss.Info())
	}
	// No server seen yet: the prefetch of "latest" is used for a dev server version.
	dev := &fakeOBS{version: "dev", replies: map[string]string{"GetVersion": `{"obsWebSocketVersion":"dev"}`}}
	src.data[""] = obstest.ProtocolJSON
	src.calls = nil
	ss = s.Warm(context.Background(), dev, s.Prefetch(context.Background(), ""))
	if ss.Protocol() == nil || len(src.calls) != 1 {
		t.Fatalf("calls %v", src.calls)
	}
}
