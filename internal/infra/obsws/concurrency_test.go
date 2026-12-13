package obsws_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
)

// Responses are matched to requests by id, even when many are in flight.
func TestConcurrentCalls(t *testing.T) {
	s := obstest.New(t, "")
	s.Handle("Echo", func(d map[string]any) (any, int, string) { return d, 100, "" })
	c := dial(t, s, "", 0)
	var wg sync.WaitGroup
	errs := make(chan error, 200)
	for i := range 200 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b, err := c.Call(obstest.Context(t), "Echo", map[string]any{"n": i})
			if err == nil && !strings.Contains(string(b), fmt.Sprintf(`"n":%d}`, i)) {
				err = fmt.Errorf("call %d got %s", i, b)
			}
			if err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

// Events never block responses, even when nobody reads them.
func TestUnreadEventsDoNotBlock(t *testing.T) {
	s := obstest.New(t, "")
	for i := range 400 { // more than the client's event buffer
		s.Event("SceneCreated", map[string]any{"i": i})
	}
	c := dial(t, s, "", 0xFFF)
	for range 5 {
		if _, err := c.Call(obstest.Context(t), "GetVersion", nil); err != nil {
			t.Fatal(err)
		}
	}
}
