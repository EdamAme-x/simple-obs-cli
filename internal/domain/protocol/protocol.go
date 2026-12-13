// Package protocol models the obs-websocket protocol description (protocol.json).
//
// The description is data, not code: obs-cli downloads the one matching the
// connected OBS and treats everything it does not know as a pass-through.
package protocol

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/valid"
)

type Field struct {
	Name         string  `json:"valueName" validate:"required"`
	Type         string  `json:"valueType" validate:"required"`
	Description  string  `json:"valueDescription"`
	Restrictions *string `json:"valueRestrictions,omitempty"`
	Optional     bool    `json:"valueOptional,omitempty"`
	OptBehavior  *string `json:"valueOptionalBehavior,omitempty"`
}

type Request struct {
	Type        string  `json:"requestType" validate:"required"`
	Description string  `json:"description"`
	Category    string  `json:"category"`
	Deprecated  bool    `json:"deprecated"`
	Since       string  `json:"initialVersion"`
	Fields      []Field `json:"requestFields" validate:"dive"`
	Response    []Field `json:"responseFields" validate:"dive"`
}

type Event struct {
	Type         string  `json:"eventType" validate:"required"`
	Description  string  `json:"description"`
	Category     string  `json:"category"`
	Subscription string  `json:"eventSubscription"`
	Fields       []Field `json:"dataFields" validate:"dive"`
}

// Enum is one enum of the description, e.g. EventSubscription or WebSocketOpCode.
type Enum struct {
	Type        string      `json:"enumType" validate:"required"`
	Identifiers []EnumValue `json:"enumIdentifiers" validate:"dive"`
}

// EnumValue keeps the value as written: 2, -1, "(1 << 16)" or an expression of other identifiers.
type EnumValue struct {
	Name  string          `json:"enumIdentifier" validate:"required"`
	Value json.RawMessage `json:"enumValue"`
}

// Protocol is an indexed protocol description.
type Protocol struct {
	Requests []Request
	Events   []Event
	Enums    []Enum
	reqIdx   map[string]int
	evIdx    map[string]int
}

// Parse reads protocol.json. Unknown keys are ignored so newer descriptions keep working.
func Parse(b []byte) (*Protocol, error) {
	var raw struct {
		Requests []Request `json:"requests" validate:"required,min=1,dive"`
		Events   []Event   `json:"events" validate:"dive"`
		Enums    []Enum    `json:"enums" validate:"dive"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("protocol: %w", err)
	}
	if err := valid.Struct("protocol", &raw); err != nil {
		return nil, err
	}
	p := New(raw.Requests, raw.Events)
	p.Enums = raw.Enums
	return p, nil
}

// New indexes requests and events.
func New(reqs []Request, events []Event) *Protocol {
	p := &Protocol{Requests: reqs, Events: events, reqIdx: make(map[string]int, len(reqs)), evIdx: make(map[string]int, len(events))}
	for i := range reqs {
		r := &reqs[i]
		// Empty lists stay [] in JSON output, whichever codec produced them.
		r.Fields, r.Response = nonNil(r.Fields), nonNil(r.Response)
		p.reqIdx[Normalize(r.Type)] = i
	}
	for i := range events {
		events[i].Fields = nonNil(events[i].Fields)
		p.evIdx[Normalize(events[i].Type)] = i
	}
	return p
}

// Request finds a request by any spelling (GetSceneList, get-scene-list, get_scene_list).
func (p *Protocol) Request(name string) (*Request, bool) {
	if p == nil {
		return nil, false
	}
	i, ok := p.reqIdx[Normalize(name)]
	if !ok {
		return nil, false
	}
	return &p.Requests[i], true
}

// Event finds an event by any spelling.
func (p *Protocol) Event(name string) (*Event, bool) {
	if p == nil {
		return nil, false
	}
	i, ok := p.evIdx[Normalize(name)]
	if !ok {
		return nil, false
	}
	return &p.Events[i], true
}

// Categories returns request categories, sorted.
func (p *Protocol) Categories() []string {
	if p == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, r := range p.Requests {
		if !seen[r.Category] {
			seen[r.Category] = true
			out = append(out, r.Category)
		}
	}
	sort.Strings(out)
	return out
}

// ByCategory returns the requests of a category in protocol order.
func (p *Protocol) ByCategory(cat string) []Request {
	if p == nil {
		return nil
	}
	var out []Request
	nc := Normalize(cat)
	for _, r := range p.Requests {
		if Normalize(r.Category) == nc {
			out = append(out, r)
		}
	}
	return out
}

// Field returns the request field for a key; dotted keys match their parent object.
func (r *Request) Field(key string) (*Field, bool) {
	for i, f := range r.Fields {
		if f.Name == key {
			return &r.Fields[i], true
		}
	}
	for i, f := range r.Fields {
		if strings.HasPrefix(key, f.Name+".") {
			return &r.Fields[i], true
		}
	}
	return nil, false
}

// FieldByFlag finds a top-level field from a flag name in any spelling:
// scene-name, sceneName and scene_name all match sceneName.
func (r *Request) FieldByFlag(name string) (*Field, bool) {
	n := Normalize(name)
	for i, f := range r.Fields {
		if !strings.Contains(f.Name, ".") && Normalize(f.Name) == n {
			return &r.Fields[i], true
		}
	}
	return nil, false
}

// PositionalFields are the fields bare CLI values fill, in order: everything
// except UUID alternatives and nested sub-fields.
func (r *Request) PositionalFields() []Field {
	var out []Field
	for _, f := range r.Fields {
		if !strings.HasSuffix(f.Name, "Uuid") && !strings.Contains(f.Name, ".") {
			out = append(out, f)
		}
	}
	return out
}

func nonNil(f []Field) []Field {
	if f == nil {
		return []Field{}
	}
	return f
}
