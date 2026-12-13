package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/protocol"
)

var keyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*$`)

// BuildData turns request arguments into requestData.
//
//	key=value   typed by the protocol field (without a description: true/false/numbers are guessed)
//	key:=json   raw JSON value
//	a.b=value   nested object field
//	{...} / -   JSON object, literal or from stdin
//	--key value / --key=value   the same as key=value; key in any spelling (--scene-name)
//	--          later arguments are never --key flags
//	value       positional: fills the request's fields in order (UUID and nested fields skipped)
func BuildData(spec *protocol.Request, args []string, stdin io.Reader) (map[string]any, error) {
	data := map[string]any{}
	var positional []string
	literal := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--" && !literal:
			literal = true
		case !literal && len(a) > 2 && strings.HasPrefix(a, "--"):
			kv, used, err := flagArg(spec, a[2:], args[i+1:])
			if err != nil {
				return nil, err
			}
			i += used
			if _, err := keyValue(spec, data, kv); err != nil {
				return nil, err
			}
		case a == "-":
			if stdin == nil {
				return nil, fmt.Errorf("no stdin")
			}
			b, err := io.ReadAll(stdin)
			if err != nil {
				return nil, err
			}
			if err := mergeJSON(data, string(b)); err != nil {
				return nil, err
			}
		case strings.HasPrefix(strings.TrimSpace(a), "{"):
			if err := mergeJSON(data, a); err != nil {
				return nil, err
			}
		default:
			ok, err := keyValue(spec, data, a)
			if err != nil {
				return nil, err
			}
			if !ok {
				positional = append(positional, a)
			}
		}
	}
	return data, fillPositional(spec, data, positional)
}

// flagArg turns --name[=value] (value from the next argument if needed) into
// key=value; used is how many following arguments it consumed.
func flagArg(spec *protocol.Request, flag string, next []string) (kv string, used int, err error) {
	name, value, hasValue := strings.Cut(flag, "=")
	var key string
	boolean := false
	head, sub, nested := strings.Cut(name, ".") // --input-settings.font.size: the rest is a path inside the field
	if spec != nil {
		f, ok := spec.FieldByFlag(head)
		if !ok {
			return "", 0, fmt.Errorf("unknown argument --%s for %s (see: obs-cli help %s)", head, protocol.Kebab(spec.Type), protocol.Kebab(spec.Type))
		}
		key, boolean = f.Name, f.Type == "Boolean" && !nested
	} else {
		key = lowerFirst(protocol.Pascal(head))
	}
	if nested {
		key += "." + sub
	}
	if !keyRe.MatchString(key) {
		return "", 0, fmt.Errorf("invalid argument --%s", name)
	}
	switch {
	case hasValue:
	case boolean && (len(next) == 0 || (next[0] != "true" && next[0] != "false")):
		value = "true" // --input-muted
	case len(next) == 0:
		return "", 0, fmt.Errorf("--%s needs a value", name)
	default:
		value, used = next[0], 1
	}
	return key + "=" + value, used, nil
}

func lowerFirst(s string) string {
	if s == "" || s[0] < 'A' || s[0] > 'Z' {
		return s
	}
	return string(s[0]+'a'-'A') + s[1:]
}

// keyValue handles key=value and key:=json; ok is false for positional values.
func keyValue(spec *protocol.Request, data map[string]any, a string) (bool, error) {
	if k, v, ok := strings.Cut(a, ":="); ok && keyRe.MatchString(k) {
		var x any
		if err := json.Unmarshal([]byte(v), &x); err != nil {
			return true, fmt.Errorf("%s: invalid JSON: %w", k, err)
		}
		setPath(data, k, x)
		return true, nil
	}
	k, v, ok := strings.Cut(a, "=")
	if !ok || !keyRe.MatchString(k) {
		return false, nil
	}
	if spec == nil {
		setPath(data, k, guess(v))
		return true, nil
	}
	f, known := spec.Field(k)
	if !known {
		return true, fmt.Errorf("unknown argument %q for %s (see: obs-cli help %s)", k, protocol.Kebab(spec.Type), protocol.Kebab(spec.Type))
	}
	x, err := protocol.Coerce(f, v)
	if err != nil {
		return true, fmt.Errorf("%s: %w", k, err)
	}
	setPath(data, k, x)
	return true, nil
}

func fillPositional(spec *protocol.Request, data map[string]any, values []string) error {
	if len(values) == 0 {
		return nil
	}
	if spec == nil {
		return fmt.Errorf("value %q needs the key=value form (no protocol description for this request)", values[0])
	}
	for _, f := range spec.PositionalFields() {
		if len(values) == 0 {
			return nil
		}
		if _, set := data[f.Name]; set {
			continue
		}
		x, err := protocol.Coerce(&f, values[0])
		if err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
		data[f.Name] = x
		values = values[1:]
	}
	if len(values) > 0 {
		return fmt.Errorf("too many arguments %q (see: obs-cli help %s)", values, protocol.Kebab(spec.Type))
	}
	return nil
}

// guess types a value when no protocol description is available.
func guess(v string) any {
	if b, err := strconv.ParseBool(v); err == nil && (v == "true" || v == "false") {
		return b
	}
	if i, err := strconv.ParseInt(v, 10, 64); err == nil {
		return i
	}
	if f, err := strconv.ParseFloat(v, 64); err == nil && !strings.ContainsAny(v, "xXnN") {
		return f
	}
	return v
}

func mergeJSON(dst map[string]any, s string) error {
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return fmt.Errorf("invalid JSON object: %w", err)
	}
	for k, v := range m {
		dst[k] = v
	}
	return nil
}

func setPath(m map[string]any, path string, v any) {
	parts := strings.Split(path, ".")
	for _, p := range parts[:len(parts)-1] {
		next, ok := m[p].(map[string]any)
		if !ok {
			next = map[string]any{}
			m[p] = next
		}
		m = next
	}
	m[parts[len(parts)-1]] = v
}
