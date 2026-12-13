// Package connection decides where and how to connect to OBS.
package connection

import (
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultPort    = 4455
	DefaultTimeout = 5 * time.Second
)

// Layer is one source of settings; empty values defer to the next layer.
type Layer struct {
	URL, Password, Timeout string
}

// Local is OBS's own WebSocket server configuration on this machine.
type Local struct {
	Path          string
	ServerEnabled bool
	Port          int
	AuthRequired  bool
	Password      string
}

// Settings is the resolved connection.
type Settings struct {
	URL      string
	Password string
	Timeout  time.Duration
	Source   string // where the URL came from: flag/env/config file/obs settings/default
}

// Resolve merges layers in priority order (flags, env, config file), then OBS's
// local settings, then defaults. The local password is only used for loopback
// URLs so it is never sent to another machine's challenge.
func Resolve(layers []NamedLayer, local *Local) (Settings, error) {
	s := Settings{Timeout: DefaultTimeout}
	var timeout string
	for _, l := range layers {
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
		d, err := time.ParseDuration(timeout)
		if err != nil || d <= 0 {
			return s, &InvalidTimeoutError{Value: timeout}
		}
		s.Timeout = d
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
	return s, nil
}

// NamedLayer is a Layer labelled with its origin.
type NamedLayer struct {
	Name string
	Layer
}

// InvalidTimeoutError reports an unparsable timeout.
type InvalidTimeoutError struct{ Value string }

func (e *InvalidTimeoutError) Error() string {
	return "invalid timeout " + strconv.Quote(e.Value) + " (use a duration like 5s or 500ms)"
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
