package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/EdamAme-x/simple-obs-cli/internal/spec"
)

var keyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*$`)

// buildData turns CLI args into requestData.
//
//	key=value   value converted using the field's type from the protocol
//	key:=json   raw JSON value
//	{...} / -   JSON object (literal / from stdin)
//	value       positional: fills the next field (uuid fields skipped)
func buildData(r *spec.Request, args []string, stdin io.Reader) (map[string]any, error) {
	data := map[string]any{}
	var positional []string
	for _, a := range args {
		switch {
		case a == "-":
			b, err := io.ReadAll(stdin)
			if err != nil {
				return nil, err
			}
			if err := mergeJSON(data, string(b)); err != nil {
				return nil, err
			}
		case strings.HasPrefix(a, "{"):
			if err := mergeJSON(data, a); err != nil {
				return nil, err
			}
		default:
			if k, v, ok := strings.Cut(a, ":="); ok && keyRe.MatchString(k) {
				var x any
				if err := json.Unmarshal([]byte(v), &x); err != nil {
					return nil, fmt.Errorf("%s: invalid JSON: %w", k, err)
				}
				setPath(data, k, x)
				continue
			}
			if k, v, ok := strings.Cut(a, "="); ok && keyRe.MatchString(k) {
				f := field(r, k)
				if r != nil && f == nil {
					return nil, fmt.Errorf("unknown argument %q (see: obs-cli help %s)", k, spec.Kebab(r.Type))
				}
				x, err := coerce(f, v)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", k, err)
				}
				setPath(data, k, x)
				continue
			}
			positional = append(positional, a)
		}
	}
	if len(positional) > 0 {
		if r == nil {
			return nil, fmt.Errorf("positional value %q needs key=value form here", positional[0])
		}
		for _, f := range r.Fields {
			if len(positional) == 0 {
				break
			}
			if _, set := data[f.Name]; set || strings.HasSuffix(f.Name, "Uuid") || strings.Contains(f.Name, ".") {
				continue
			}
			x, err := coerce(&f, positional[0])
			if err != nil {
				return nil, fmt.Errorf("%s: %w", f.Name, err)
			}
			data[f.Name] = x
			positional = positional[1:]
		}
		if len(positional) > 0 {
			return nil, fmt.Errorf("too many arguments: %v (see: obs-cli help %s)", positional, spec.Kebab(r.Type))
		}
	}
	return data, nil
}

func field(r *spec.Request, name string) *spec.Field {
	if r == nil {
		return nil
	}
	for i, f := range r.Fields {
		if f.Name == name || strings.HasPrefix(name, f.Name+".") {
			return &r.Fields[i]
		}
	}
	return nil
}

func coerce(f *spec.Field, v string) (any, error) {
	if f == nil || f.Type == "String" {
		return v, nil
	}
	switch f.Type {
	case "Number":
		if i, err := strconv.ParseInt(v, 10, 64); err == nil {
			return i, nil
		}
		n, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return nil, fmt.Errorf("expected a number, got %q", v)
		}
		return n, nil
	case "Boolean":
		b, err := strconv.ParseBool(v)
		if err != nil {
			return nil, fmt.Errorf("expected true/false, got %q", v)
		}
		return b, nil
	}
	var x any
	if json.Unmarshal([]byte(v), &x) == nil {
		return x, nil
	}
	return v, nil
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
