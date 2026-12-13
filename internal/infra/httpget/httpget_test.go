package httpget

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

func TestCheckURL(t *testing.T) {
	for _, u := range []string{"https://example.com/x", "http://127.0.0.1:8/x", "http://localhost/x", "http://[::1]/x"} {
		if err := CheckURL(u); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
	for _, u := range []string{"http://example.com/x", "ftp://127.0.0.1/x", "file:///etc/passwd", "://bad"} {
		if err := CheckURL(u); err == nil {
			t.Errorf("%s accepted", u)
		}
	}
}

func TestGet(t *testing.T) {
	var ua string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua = r.UserAgent()
		switch r.URL.Path {
		case "/ok":
			_, _ = w.Write([]byte("hello"))
		case "/big":
			_, _ = w.Write([]byte(strings.Repeat("x", 11)))
		case "/err":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	b, err := Get(ctx, srv.Client(), srv.URL+"/ok", 10)
	if err != nil || string(b) != "hello" || ua != UserAgent {
		t.Fatalf("%s %v %q", b, err, ua)
	}
	if _, err := Get(ctx, srv.Client(), srv.URL+"/missing", 10); !errors.Is(err, usecase.ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := Get(ctx, srv.Client(), srv.URL+"/err", 10); err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatal(err)
	}
	if _, err := Get(ctx, srv.Client(), srv.URL+"/big", 10); err == nil || !strings.Contains(err.Error(), "larger") {
		t.Fatal(err)
	}
	if _, err := Get(ctx, srv.Client(), "http://example.com", 10); err == nil {
		t.Fatal("plain http accepted")
	}
	srv.Close()
	if _, err := Get(ctx, srv.Client(), srv.URL+"/ok", 10); err == nil {
		t.Fatal("closed server succeeded")
	}
	if _, err := Get(nil, http.DefaultClient, "http://127.0.0.1/x", 1); err == nil { //nolint:staticcheck // nil ctx on purpose
		t.Fatal("nil context accepted")
	}
}
