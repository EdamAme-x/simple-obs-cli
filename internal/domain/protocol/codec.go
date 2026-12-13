package protocol

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"errors"
	"fmt"
)

// Compiled form: protocol.json is validated once when downloaded and cached as
// gob, which decodes ~9x faster than the JSON on every start. The header pins
// the format version and a SHA-256 of the payload, so a corrupt or foreign
// file is rejected (and re-downloaded) instead of being trusted.
const codecMagic = "obs-cli protocol v2\n" // v2: enums

type compiled struct {
	Requests []Request
	Events   []Event
	Enums    []Enum
}

// Encode returns the compiled form of p.
func Encode(p *Protocol) ([]byte, error) {
	var payload bytes.Buffer
	if err := gob.NewEncoder(&payload).Encode(compiled{p.Requests, p.Events, p.Enums}); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(payload.Bytes())
	out := make([]byte, 0, len(codecMagic)+len(sum)+payload.Len())
	out = append(out, codecMagic...)
	out = append(out, sum[:]...)
	return append(out, payload.Bytes()...), nil
}

// ErrCorrupt means compiled data failed its integrity check.
var ErrCorrupt = errors.New("protocol: corrupt compiled data")

// Decode reads data written by Encode.
func Decode(b []byte) (*Protocol, error) {
	rest, ok := bytes.CutPrefix(b, []byte(codecMagic))
	if !ok || len(rest) < sha256.Size {
		return nil, ErrCorrupt
	}
	sum, payload := rest[:sha256.Size], rest[sha256.Size:]
	if got := sha256.Sum256(payload); !bytes.Equal(got[:], sum) {
		return nil, ErrCorrupt
	}
	var c compiled
	if err := gob.NewDecoder(bytes.NewReader(payload)).Decode(&c); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCorrupt, err)
	}
	if len(c.Requests) == 0 {
		return nil, ErrCorrupt
	}
	p := New(c.Requests, c.Events)
	p.Enums = c.Enums
	return p, nil
}
