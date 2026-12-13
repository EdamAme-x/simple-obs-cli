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

// AvailableRequests lists the fixture's request types, as GetVersion reports them.
func AvailableRequests() []string {
	p, err := protocol.Parse(ProtocolJSON)
	if err != nil {
		panic(err) // the embedded fixture is broken
	}
	out := make([]string, len(p.Requests))
	for i, r := range p.Requests {
		out[i] = r.Type
	}
	return out
}
