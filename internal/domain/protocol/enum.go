package protocol

import (
	"encoding/json"
	"strconv"
	"strings"
)

// EnumValue resolves an identifier of an enum to its number, in any spelling
// of either name (EventSubscription/InputVolumeMeters, request-batch-execution-type/parallel).
// Values may be numbers, "(1 << n)" or "|"-joined identifiers of the same enum.
func (p *Protocol) EnumValue(enumType, name string) (int64, bool) {
	e := p.enum(enumType)
	if e == nil {
		return 0, false
	}
	return e.value(Normalize(name), 0)
}

// EnumNames lists the identifiers of an enum (for help and error messages).
func (p *Protocol) EnumNames(enumType string) []string {
	e := p.enum(enumType)
	if e == nil {
		return nil
	}
	out := make([]string, 0, len(e.Identifiers))
	for _, v := range e.Identifiers {
		out = append(out, v.Name)
	}
	return out
}

func (p *Protocol) enum(enumType string) *Enum {
	if p == nil {
		return nil
	}
	n := Normalize(enumType)
	for i := range p.Enums {
		if Normalize(p.Enums[i].Type) == n {
			return &p.Enums[i]
		}
	}
	return nil
}

func (e *Enum) value(name string, depth int) (int64, bool) {
	if depth > 8 { // identifiers referring to each other in a loop
		return 0, false
	}
	for _, v := range e.Identifiers {
		if Normalize(v.Name) == name {
			return e.eval(v.Value, depth)
		}
	}
	return 0, false
}

func (e *Enum) eval(raw json.RawMessage, depth int) (int64, bool) {
	var n int64
	if json.Unmarshal(raw, &n) == nil {
		return n, true
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return 0, false
	}
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(s), "("), ")"))
	if i, err := strconv.ParseInt(s, 0, 64); err == nil {
		return i, true
	}
	if a, b, ok := strings.Cut(s, "<<"); ok {
		x, err1 := strconv.ParseInt(strings.TrimSpace(a), 0, 64)
		y, err2 := strconv.ParseUint(strings.TrimSpace(b), 0, 6)
		if err1 != nil || err2 != nil {
			return 0, false
		}
		return x << y, true
	}
	if strings.Contains(s, "|") {
		var out int64
		for part := range strings.SplitSeq(s, "|") {
			v, ok := e.value(Normalize(strings.TrimSpace(part)), depth+1)
			if !ok {
				return 0, false
			}
			out |= v
		}
		return out, true
	}
	return 0, false
}
