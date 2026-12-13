package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/protocol"
	"github.com/EdamAme-x/simple-obs-cli/internal/domain/release"
	"github.com/EdamAme-x/simple-obs-cli/internal/domain/valid"
)

// ProtocolService provides the protocol description for an obs-websocket
// version: from the cache, else downloaded and cached. Released versions are
// immutable and cached forever; "latest" is refreshed after LatestTTL.
type ProtocolService struct {
	Source    ProtocolSource
	Cache     Cache
	Now       Clock
	LatestTTL time.Duration
	// FetchTimeout bounds downloads so commands stay fast when offline.
	FetchTimeout time.Duration
}

// ProtocolInfo says which description was used.
type ProtocolInfo struct {
	Version string // obs-websocket version, or "latest"
	Origin  string // cache, download, stale cache, none
	Err     error  // why nothing better was available
}

// Cache entries hold the compiled form (see protocol.Encode); the ".bin"
// suffix keeps them apart from caches written by older obs-cli versions.
const latestKey = "protocol/latest.bin"

func versionKey(v string) string { return "protocol/" + release.Canonical(v) + ".bin" }

// Load returns the description for version ("" = latest). It never fails:
// without a description obs-cli works as a plain pass-through.
func (s *ProtocolService) Load(ctx context.Context, version string) (*protocol.Protocol, ProtocolInfo) {
	if release.IsVersion(version) {
		if p, ok := s.cached(versionKey(version)); ok {
			return p, ProtocolInfo{Version: release.Canonical(version), Origin: "cache"}
		}
		if p, err := s.download(ctx, release.Canonical(version), versionKey(version)); err == nil {
			return p, ProtocolInfo{Version: release.Canonical(version), Origin: "download"}
		}
		// Unreleased or unknown server version: fall back to latest.
	}
	return s.latest(ctx)
}

func (s *ProtocolService) latest(ctx context.Context) (*protocol.Protocol, ProtocolInfo) {
	info := ProtocolInfo{Version: "latest"}
	cached, mod, cachedOK := s.cachedAt(latestKey)
	if cachedOK && !s.Now().Before(mod) && s.Now().Sub(mod) < s.LatestTTL {
		info.Origin = "cache"
		return cached, info
	}
	p, err := s.download(ctx, "", latestKey)
	switch {
	case err == nil:
		info.Origin = "download"
		return p, info
	case cachedOK:
		info.Origin, info.Err = "stale cache", err
		return cached, info
	default:
		info.Origin, info.Err = "none", err
		return nil, info
	}
}

func (s *ProtocolService) cached(key string) (*protocol.Protocol, bool) {
	p, _, ok := s.cachedAt(key)
	return p, ok
}

func (s *ProtocolService) cachedAt(key string) (*protocol.Protocol, time.Time, bool) {
	if s.Cache == nil {
		return nil, time.Time{}, false
	}
	b, mod, err := s.Cache.Read(key)
	if err != nil {
		return nil, time.Time{}, false
	}
	p, err := protocol.Decode(b)
	return p, mod, err == nil
}

func (s *ProtocolService) download(ctx context.Context, version, key string) (*protocol.Protocol, error) {
	if s.Source == nil {
		return nil, errors.New("protocol download disabled")
	}
	if s.FetchTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.FetchTimeout)
		defer cancel()
	}
	b, err := s.Source.Fetch(ctx, version)
	if err != nil {
		return nil, err
	}
	p, err := protocol.Parse(b)
	if err != nil {
		return nil, err
	}
	if s.Cache != nil {
		if enc, err := protocol.Encode(p); err == nil {
			_ = s.Cache.Write(key, enc) // a cache failure only costs a download next time
		}
	}
	return p, nil
}

// ServerInfo is what obs-cli remembers about the OBS it last talked to.
type ServerInfo struct {
	WebSocketVersion  string    `json:"obsWebSocketVersion" validate:"required"`
	OBSVersion        string    `json:"obsVersion"`
	AvailableRequests []string  `json:"availableRequests" validate:"dive,required"`
	SeenAt            time.Time `json:"seenAt" validate:"required"`
}

const serverKey = "server.json"

// ServerInfoTTL is how long the request list of an unchanged server is trusted.
const ServerInfoTTL = 24 * time.Hour

// LastServer returns the remembered server, if any.
func (s *ProtocolService) LastServer() (ServerInfo, bool) {
	var si ServerInfo
	if s.Cache == nil {
		return si, false
	}
	b, _, err := s.Cache.Read(serverKey)
	if err != nil || json.Unmarshal(b, &si) != nil || valid.Struct("server info", si) != nil {
		return ServerInfo{}, false
	}
	return si, true
}

// Session is a connected OBS. Its protocol description is loaded only when
// a command needs it (typed arguments, help, suggestions), so plain requests
// never pay for it.
type Session struct {
	OBS    OBS
	Server ServerInfo

	svc      *ProtocolService
	ctx      context.Context
	prefetch *ProtocolFuture
	load     func() (*protocol.Protocol, ProtocolInfo)
}

// Protocol returns the description matching the connected server (nil if unavailable).
func (s *Session) Protocol() *protocol.Protocol { p, _ := s.load(); return p }

// Info says where the description came from.
func (s *Session) Info() ProtocolInfo { _, i := s.load(); return i }

// ProtocolFuture is a description being loaded in the background.
type ProtocolFuture struct {
	version string
	done    chan struct{}
	p       *protocol.Protocol
	info    ProtocolInfo
}

// Prefetch starts loading the description for version (typically the last
// server seen) so it is ready when the connection is: decoding overlaps the
// network round trips of connecting.
func (s *ProtocolService) Prefetch(ctx context.Context, version string) *ProtocolFuture {
	f := &ProtocolFuture{version: version, done: make(chan struct{})}
	go func() {
		defer close(f.done)
		f.p, f.info = s.Load(ctx, version)
	}()
	return f
}

// Warm runs on every connect: it refreshes the remembered server info when the
// server changed (or the info is old). prefetch may be nil.
func (s *ProtocolService) Warm(ctx context.Context, obs OBS, prefetch *ProtocolFuture) *Session {
	si, ok := s.LastServer()
	if !ok || si.WebSocketVersion != obs.ServerVersion() || s.Now().Sub(si.SeenAt) > ServerInfoTTL {
		if fresh, err := fetchServerInfo(ctx, obs); err == nil {
			fresh.SeenAt = s.Now()
			si = fresh
			if b, err := json.Marshal(si); err == nil && s.Cache != nil {
				_ = s.Cache.Write(serverKey, b)
			}
		} else {
			si = ServerInfo{WebSocketVersion: obs.ServerVersion()}
		}
	}
	sess := &Session{OBS: obs, Server: si, svc: s, ctx: ctx, prefetch: prefetch}
	sess.load = sync.OnceValues(func() (*protocol.Protocol, ProtocolInfo) {
		v := obs.ServerVersion()
		if f := sess.prefetch; f != nil {
			<-f.done
			if f.version == v || (!release.IsVersion(v) && !release.IsVersion(f.version)) {
				return f.p, f.info
			}
		}
		return s.Load(sess.ctx, v) // a different server than prefetched
	})
	return sess
}

func fetchServerInfo(ctx context.Context, obs OBS) (ServerInfo, error) {
	var si ServerInfo
	res, err := obs.Call(ctx, "GetVersion", nil)
	if err != nil {
		return si, err
	}
	err = json.Unmarshal(res, &si)
	if si.WebSocketVersion == "" {
		si.WebSocketVersion = obs.ServerVersion()
	}
	return si, err
}
