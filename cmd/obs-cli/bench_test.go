package main

import (
	"context"
	"io"
	"testing"
)

// BenchmarkHelp measures obs-cli without arguments using the real cache
// (run obs-cli once first so the protocol description is cached).
func BenchmarkHelp(b *testing.B) {
	b.Setenv("OBS_CLI_NO_UPDATE_NOTICE", "1")
	for b.Loop() {
		a := newApp()
		a.Stdout, a.Stderr = io.Discard, io.Discard
		a.Main(context.Background(), nil)
	}
}
