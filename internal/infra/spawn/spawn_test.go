package spawn

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The child keeps running after start returns, and its output goes nowhere.
func TestDetachedChildRuns(t *testing.T) {
	if os.Getenv("SPAWN_CHILD") != "" {
		_ = os.WriteFile(os.Getenv("SPAWN_CHILD"), []byte("ran"), 0o600)
		os.Exit(0)
	}
	marker := filepath.Join(t.TempDir(), "marker")
	t.Setenv("SPAWN_CHILD", marker)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := start(exe, "-test.run=^TestDetachedChildRuns$"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if b, err := os.ReadFile(marker); err == nil && string(b) == "ran" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("child did not run")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestStartErrors(t *testing.T) {
	if err := start(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("started a missing executable")
	}
	if detach() == nil {
		t.Fatal("no process attributes")
	}
}
