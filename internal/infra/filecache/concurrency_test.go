package filecache

import (
	"bytes"
	"sync"
	"testing"
)

// Concurrent obs-cli runs never observe a partially written file.
func TestConcurrentWritesAreAtomic(t *testing.T) {
	d := Dir{Path: t.TempDir()}
	a, b := bytes.Repeat([]byte("a"), 1<<16), bytes.Repeat([]byte("b"), 1<<16)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			data := a
			if i%2 == 1 {
				data = b
			}
			if err := d.Write("k.json", data); err != nil {
				t.Error(err)
			}
		}()
		go func() {
			defer wg.Done()
			got, _, err := d.Read("k.json")
			if err == nil && !bytes.Equal(got, a) && !bytes.Equal(got, b) {
				t.Error("torn read")
			}
		}()
	}
	wg.Wait()
}
