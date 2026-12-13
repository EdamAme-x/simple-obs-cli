package obstest

import (
	_ "embed"
	"testing"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/protocol"
)

// ProtocolJSON is a small protocol description in upstream format, written for tests.
//
//go:embed testdata/protocol.json
var ProtocolJSON []byte

// Protocol parses ProtocolJSON.
func Protocol(t testing.TB) *protocol.Protocol {
	t.Helper()
	p, err := protocol.Parse(ProtocolJSON)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
