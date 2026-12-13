package protocol_test

import (
	"os"
	"testing"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/protocol"
	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
)

// BenchmarkParse measures the per-run cost of loading the cached description
// (set OBS_CLI_UPSTREAM_PROTOCOL for the full upstream file).
func BenchmarkParse(b *testing.B) {
	data := obstest.ProtocolJSON
	if p := os.Getenv("OBS_CLI_UPSTREAM_PROTOCOL"); p != "" {
		var err error
		if data, err = os.ReadFile(p); err != nil {
			b.Fatal(err)
		}
	}
	b.SetBytes(int64(len(data)))
	for b.Loop() {
		if _, err := protocol.Parse(data); err != nil {
			b.Fatal(err)
		}
	}
}
