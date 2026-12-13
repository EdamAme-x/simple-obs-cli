package usecase_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/connection"
	"github.com/EdamAme-x/simple-obs-cli/internal/infra/obsws"
	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

func layer(url, pw, timeout string) []connection.NamedLayer {
	return []connection.NamedLayer{{Name: "flag", Layer: connection.Layer{URL: url, Password: pw, Timeout: timeout}}}
}

func TestConnect(t *testing.T) {
	s := obstest.New(t, "pw")
	c := &usecase.Connector{Dialer: obsws.Dialer{}, Local: localFunc(func() *connection.Local {
		return &connection.Local{ServerEnabled: true, Port: s.Port, AuthRequired: true, Password: "pw"}
	})}
	obs, set, err := c.Connect(context.Background(), nil, 0)
	if err != nil || set.Source != "obs settings" {
		t.Fatalf("%+v %v", set, err)
	}
	_ = obs.Close()
	// Explicit layers win.
	if _, _, err := c.Connect(context.Background(), layer(s.URL, "wrong", ""), 0); !errors.Is(err, obsws.ErrAuthFailed) {
		t.Fatal(err)
	}
}

func TestConnectHints(t *testing.T) {
	disabled := &usecase.Connector{Dialer: obsws.Dialer{}, Local: localFunc(func() *connection.Local {
		return &connection.Local{ServerEnabled: false, Port: 1}
	})}
	_, _, err := disabled.Connect(context.Background(), nil, 0)
	var ce *usecase.ConnectError
	if !errors.As(err, &ce) || !strings.Contains(err.Error(), "hint: enable it in OBS") {
		t.Fatal(err)
	}
	none := &usecase.Connector{Dialer: obsws.Dialer{}}
	_, _, err = none.Connect(context.Background(), layer("ws://127.0.0.1:1", "", "1s"), 0)
	if !errors.As(err, &ce) || !strings.Contains(err.Error(), "is OBS running") {
		t.Fatal(err)
	}
	_, _, err = none.Connect(context.Background(), layer("ws://192.0.2.1:1", "", "100ms"), 0)
	if !errors.As(err, &ce) || strings.Contains(err.Error(), "hint") || ce.Unwrap() == nil {
		t.Fatal(err)
	}
	if _, _, err := none.Connect(context.Background(), layer("", "", "-1s"), 0); err == nil || errors.As(err, &ce) {
		t.Fatal(err)
	}
}

func TestConnectTimeout(t *testing.T) {
	c := &usecase.Connector{Dialer: dialFunc(func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() })}
	start := time.Now()
	if _, _, err := c.Connect(context.Background(), layer("ws://127.0.0.1:1", "", "50ms"), 0); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("timeout not applied")
	}
}

type dialFunc func(ctx context.Context) error

func (f dialFunc) Dial(ctx context.Context, _, _ string, _ uint32) (usecase.OBS, error) {
	return nil, f(ctx)
}
