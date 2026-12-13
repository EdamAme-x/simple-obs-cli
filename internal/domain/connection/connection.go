// Package connection decides where and how to connect to OBS.
package connection

import (
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/valid"
)

const (
	DefaultPort    = 4455
	DefaultTimeout = 5 * time.Second
)

// Layer is one source of settings; empty values defer to the next layer.
type Layer struct {
	URL      string `json:"url" validate:"omitempty,wsurl|hostname_port"`
	Password string `json:"password"`
	Timeout  string `json:"timeout" validate:"omitempty,duration"`
}

// Local is OBS's own WebSocket server configuration on this machine.
type Local struct {
	Path          string
	ServerEnabled bool
	Port          int `validate:"min=1,max=65535"`
	AuthRequired  bool
	Password      string
}

// Settings is the resolved connection.
type Settings struct {
	URL      string        `json:"url" validate:"required,wsurl"`
	Password string        `json:"password"`
	Timeout  time.Duration `json:"timeout" validate:"gt=0"`
	Source   string        `json:"source"` // flag/env/config file/obs settings/default
}

// Resolve merges layers in priority order (flags, env, config file), then OBS's
// local settings, then defaults. The local password is only used for loopback
// URLs so it is never sent to another machine's challenge.
func Resolve(layers []NamedLayer, local *Local) (Settings, error) {
	s := Settings{Timeout: DefaultTimeout}
	var timeout string
	for _, l := range layers {
		if err := valid.Struct(l.Name, l.Layer); err != nil {
			return s, err
		}
		if s.URL == "" && l.URL != "" {
			s.URL, s.Source = l.URL, l.Name
		}
		if s.Password == "" {
			s.Password = l.Password
		}
		if timeout == "" {
			timeout = l.Timeout
		}
	}
	if timeout != "" {
		s.Timeout, _ = time.ParseDuration(timeout) // validated above
	}
	if local != nil && valid.Struct("obs settings", local) != nil {
		local = nil // unusable settings file: ignore it
	}
	if s.URL == "" {
		port := DefaultPort
		s.Source = "default"
		if local != nil {
			port, s.Source = local.Port, "obs settings"
		}
		s.URL = "ws://127.0.0.1:" + strconv.Itoa(port)
	}
	if !strings.Contains(s.URL, "://") {
		s.URL = "ws://" + s.URL
	}
	if s.Password == "" && local != nil && local.AuthRequired && IsLoopback(s.URL) {
		s.Password = local.Password
	}
	return s, valid.Struct("connection", s)
}

// NamedLayer is a Layer labelled with its origin.
type NamedLayer struct {
	Name string
	Layer
}

// IsLoopback reports whether a URL points at this machine.
func IsLoopback(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	h := u.Hostname()
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}
