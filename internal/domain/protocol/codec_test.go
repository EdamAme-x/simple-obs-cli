package protocol_test

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/protocol"
	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
)

func TestCodecRoundTrip(t *testing.T) {
	p := obstest.Protocol(t)
	b, err := protocol.Encode(p)
	if err != nil {
		t.Fatal(err)
	}
	q, err := protocol.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Requests, q.Requests) || !reflect.DeepEqual(p.Events, q.Events) {
		t.Fatal("round trip changed the description")
	}
	if r, ok := q.Request("set-input-mute"); !ok || r.Type != "SetInputMute" {
		t.Fatal("index not rebuilt")
	}
}

func TestCodecRejectsCorruption(t *testing.T) {
	b, _ := protocol.Encode(obstest.Protocol(t))
	cases := map[string][]byte{
		"empty":        nil,
		"json":         obstest.ProtocolJSON,
		"truncated":    b[:len(b)-10],
		"header only":  b[:25],
		"flipped byte": func() []byte { c := bytes.Clone(b); c[len(c)-5] ^= 0xFF; return c }(),
		"other format": append([]byte("obs-cli protocol v1\n"), b[20:]...), // the previous format
	}
	for name, data := range cases {
		if _, err := protocol.Decode(data); !errors.Is(err, protocol.ErrCorrupt) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func FuzzDecode(f *testing.F) {
	b, _ := protocol.Encode(mustParse(f, obstest.ProtocolJSON))
	f.Add(b)
	f.Add([]byte("obs-cli protocol v1\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := protocol.Decode(data)
		if err == nil && len(p.Requests) == 0 {
			t.Fatal("decoded an empty description")
		}
	})
}

func mustParse(tb testing.TB, b []byte) *protocol.Protocol {
	p, err := protocol.Parse(b)
	if err != nil {
		tb.Fatal(err)
	}
	return p
}

// BenchmarkDecode is the per-run cost with a warm cache.
func BenchmarkDecode(b *testing.B) {
	data := obstest.ProtocolJSON
	if p := os.Getenv("OBS_CLI_UPSTREAM_PROTOCOL"); p != "" {
		data, _ = os.ReadFile(p)
	}
	enc, err := protocol.Encode(mustParse(b, data))
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(enc)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := protocol.Decode(enc); err != nil {
			b.Fatal(err)
		}
	}
}
