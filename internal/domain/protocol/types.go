package protocol

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Coerce converts a CLI string to the JSON value a field expects. Fields of
// unknown or textual type stay strings; structured types accept JSON.
func Coerce(f *Field, v string) (any, error) {
	if f == nil {
		return v, nil
	}
	switch t := f.Type; {
	case t == "String":
		return v, nil
	case t == "Number":
		if i, err := strconv.ParseInt(v, 10, 64); err == nil {
			return i, nil
		}
		n, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return nil, fmt.Errorf("expected a number, got %q", v)
		}
		return n, nil
	case t == "Boolean":
		b, err := strconv.ParseBool(v)
		if err != nil {
			return nil, fmt.Errorf("expected true/false, got %q", v)
		}
		return b, nil
	case t == "Object", t == "Any", strings.HasPrefix(t, "Array"):
		var x any
		if json.Unmarshal([]byte(v), &x) == nil {
			return x, nil
		}
		return v, nil
	default: // types added to the protocol later
		return v, nil
	}
}

// ShortType abbreviates a protocol type for compact signatures.
func ShortType(t string) string {
	switch t {
	case "String":
		return "str"
	case "Number":
		return "num"
	case "Boolean":
		return "bool"
	case "Object":
		return "obj"
	case "Any":
		return "any"
	}
	if inner, ok := strings.CutPrefix(t, "Array<"); ok {
		return ShortType(strings.TrimSuffix(inner, ">")) + "[]"
	}
	return t
}
