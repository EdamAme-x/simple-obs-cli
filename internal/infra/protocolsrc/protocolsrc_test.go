package protocolsrc

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchRefs(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		_, _ = w.Write([]byte("{}"))
	}))
	defer srv.Close()
	s := Source{Client: srv.Client(), URLTemplate: srv.URL + "/{ref}/protocol.json"}
	for _, v := range []string{"", "latest", "v5.6.3", "5.0.0"} {
		if _, err := s.Fetch(context.Background(), v); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"/master/protocol.json", "/master/protocol.json", "/5.6.3/protocol.json", "/5.0.0/protocol.json"}
	for i := range want {
		if paths[i] != want[i] {
			t.Fatalf("%v", paths)
		}
	}
	// The default template is https and must therefore pass the URL check shape.
	if (Source{Client: srv.Client()}).URLTemplate != "" || DefaultURL[:8] != "https://" {
		t.Fatal(DefaultURL)
	}
}
