package usecase

import (
	"context"
	"encoding/json"
	"maps"
	"strings"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/protocol"
)

// MergeNestedSettings keeps sibling values when a request changes a value
// inside a nested settings object.
//
// Setters with an overlay field (SetInputSettings, SetSourceFilterSettings,
// SetCurrentSceneTransitionSettings ...) merge only the top level: a nested
// object such as font {face, size} is replaced whole, so font.size=96 would
// drop font.face. When data holds nested objects, the current settings are
// read with the getter the protocol description offers for the same field
// (a Get* request whose response has it and whose arguments the setter has)
// and the new values are merged into them. overlay=false (replace) is left alone.
func MergeNestedSettings(ctx context.Context, obs OBS, p *protocol.Protocol, spec *protocol.Request, data map[string]any) {
	if spec == nil || data == nil || !hasField(spec.Fields, "overlay") {
		return
	}
	if o, ok := data["overlay"].(bool); ok && !o {
		return
	}
	for _, f := range spec.Fields {
		settings, ok := data[f.Name].(map[string]any)
		if !ok || f.Type != "Object" || !hasNested(settings) {
			continue
		}
		getter := settingsGetter(p, spec, f.Name)
		if getter == nil {
			continue
		}
		args := map[string]any{}
		for _, gf := range getter.Fields {
			if v, ok := data[gf.Name]; ok {
				args[gf.Name] = v
			}
		}
		res, err := obs.Call(ctx, getter.Type, args)
		if err != nil {
			continue // the setter will report the problem
		}
		var cur map[string]json.RawMessage
		var current map[string]any
		if json.Unmarshal(res, &cur) != nil || json.Unmarshal(cur[f.Name], &current) != nil || current == nil {
			continue
		}
		data[f.Name] = deepMerge(current, settings)
	}
}

// settingsGetter finds the Get* request that returns field and takes only
// arguments the setter also has (e.g. GetSourceFilter for SetSourceFilterSettings).
func settingsGetter(p *protocol.Protocol, setter *protocol.Request, field string) *protocol.Request {
	if p == nil {
		return nil
	}
	for i := range p.Requests {
		g := &p.Requests[i]
		if !strings.HasPrefix(g.Type, "Get") || !hasField(g.Response, field) {
			continue
		}
		subset := true
		for _, gf := range g.Fields {
			if !hasField(setter.Fields, gf.Name) || gf.Name == field {
				subset = false
				break
			}
		}
		if subset {
			return g
		}
	}
	return nil
}

func hasField(fields []protocol.Field, name string) bool {
	for _, f := range fields {
		if f.Name == name {
			return true
		}
	}
	return false
}

func hasNested(m map[string]any) bool {
	for _, v := range m {
		if _, ok := v.(map[string]any); ok {
			return true
		}
	}
	return false
}

// deepMerge returns base with patch applied; nested objects are merged, everything else replaced.
func deepMerge(base, patch map[string]any) map[string]any {
	out := maps.Clone(base)
	for k, v := range patch {
		if pm, ok := v.(map[string]any); ok {
			if bm, ok := out[k].(map[string]any); ok {
				out[k] = deepMerge(bm, pm)
				continue
			}
		}
		out[k] = v
	}
	return out
}
