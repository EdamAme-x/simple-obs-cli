package cli_test

import (
	"bytes"
	"context"
	"testing"
)

// End-to-end costs of the common paths against the fake OBS, with a warm cache.
func benchCLI(b *testing.B, upstream bool, args ...string) {
	x := newH(b)
	if upstream {
		x.Protocol = upstreamOrFixture(b)
	}
	x.ok(args...) // warm the caches
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		var out, errb bytes.Buffer
		if code := x.app(&out, &errb).Main(context.Background(), args); code != 0 {
			b.Fatalf("exit %d: %s", code, errb.String())
		}
	}
}

func BenchmarkHelp(b *testing.B)          { benchCLI(b, true) }
func BenchmarkHelpAI(b *testing.B)        { benchCLI(b, true, "help", "ai") }
func BenchmarkRequestNoArgs(b *testing.B) { benchCLI(b, true, "get-version") }
func BenchmarkRequestArgs(b *testing.B)   { benchCLI(b, true, "set-input-mute", "Mic", "true") }
func BenchmarkStatus(b *testing.B)        { benchCLI(b, true, "status") }
func BenchmarkVersion(b *testing.B)       { benchCLI(b, true, "version") }
