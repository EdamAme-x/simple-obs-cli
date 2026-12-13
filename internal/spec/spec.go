// Package spec embeds the official obs-websocket protocol.json and renders help from it.
package spec

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode"
)

//go:embed protocol.json
var raw []byte

type Field struct {
	Name         string  `json:"valueName"`
	Type         string  `json:"valueType"`
	Desc         string  `json:"valueDescription"`
	Restrictions *string `json:"valueRestrictions"`
	Optional     bool    `json:"valueOptional"`
	OptBehavior  *string `json:"valueOptionalBehavior"`
}

type Request struct {
	Type       string  `json:"requestType"`
	Desc       string  `json:"description"`
	Category   string  `json:"category"`
	Deprecated bool    `json:"deprecated"`
	Since      string  `json:"initialVersion"`
	Fields     []Field `json:"requestFields"`
	Response   []Field `json:"responseFields"`
}

type Event struct {
	Type     string  `json:"eventType"`
	Desc     string  `json:"description"`
	Category string  `json:"category"`
	Sub      string  `json:"eventSubscription"`
	Fields   []Field `json:"dataFields"`
}

var (
	Requests []Request
	Events   []Event
	reqIdx   = map[string]*Request{}
	evIdx    = map[string]*Event{}
)

func init() {
	var p struct {
		Requests []Request `json:"requests"`
		Events   []Event   `json:"events"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		panic(err)
	}
	Requests, Events = p.Requests, p.Events
	for i := range Requests {
		reqIdx[norm(Requests[i].Type)] = &Requests[i]
	}
	for i := range Events {
		evIdx[norm(Events[i].Type)] = &Events[i]
	}
}

func norm(s string) string {
	return strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(s))
}

// FindRequest accepts GetSceneList, get-scene-list, get_scene_list, getscenelist.
func FindRequest(name string) *Request { return reqIdx[norm(name)] }
func FindEvent(name string) *Event     { return evIdx[norm(name)] }

// Kebab turns GetSceneList into get-scene-list.
func Kebab(s string) string {
	var b strings.Builder
	r := []rune(s)
	for i, c := range r {
		if unicode.IsUpper(c) && i > 0 && (unicode.IsLower(r[i-1]) || (i+1 < len(r) && unicode.IsLower(r[i+1]))) {
			b.WriteByte('-')
		}
		b.WriteRune(unicode.ToLower(c))
	}
	return b.String()
}

// Categories returns request categories in a stable order.
func Categories() []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range Requests {
		if !seen[r.Category] {
			seen[r.Category] = true
			out = append(out, r.Category)
		}
	}
	sort.Strings(out)
	return out
}

func ByCategory(cat string) []Request {
	var out []Request
	for _, r := range Requests {
		if norm(r.Category) == norm(cat) {
			out = append(out, r)
		}
	}
	return out
}

// Suggest returns request names containing the query.
func Suggest(q string) []string {
	q = norm(q)
	var out []string
	for _, r := range Requests {
		if strings.Contains(norm(r.Type), q) {
			out = append(out, Kebab(r.Type))
		}
	}
	return out
}

func short(t string) string {
	switch t {
	case "String":
		return "str"
	case "Number":
		return "num"
	case "Boolean":
		return "bool"
	case "Object":
		return "obj"
	}
	return strings.NewReplacer("Array<String>", "str[]", "Array<Object>", "obj[]", "Any", "any").Replace(t)
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return s
}

// Signature renders a compact one-line form, e.g.
// set-input-mute inputName?:str inputUuid?:str inputMuted:bool -> {}
func (r *Request) Signature() string {
	var b strings.Builder
	b.WriteString(Kebab(r.Type))
	for _, f := range r.Fields {
		opt := ""
		if f.Optional {
			opt = "?"
		}
		fmt.Fprintf(&b, " %s%s:%s", f.Name, opt, short(f.Type))
	}
	b.WriteString(" -> {")
	for i, f := range r.Response {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%s:%s", f.Name, short(f.Type))
	}
	b.WriteString("}")
	return b.String()
}

// Detail renders full help for one request.
func (r *Request) Detail() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  (%s, category: %s, since %s)\n\n%s\n", Kebab(r.Type), r.Type, r.Category, r.Since, r.Desc)
	if len(r.Fields) > 0 {
		b.WriteString("\nArguments:\n")
		for _, f := range r.Fields {
			req := "required"
			if f.Optional {
				req = "optional"
				if f.OptBehavior != nil && *f.OptBehavior != "Unknown" {
					req += ", default: " + *f.OptBehavior
				}
			}
			extra := ""
			if f.Restrictions != nil {
				extra = " [" + *f.Restrictions + "]"
			}
			fmt.Fprintf(&b, "  %-28s %-14s %s (%s)%s\n", f.Name, f.Type, f.Desc, req, extra)
		}
	}
	if len(r.Response) > 0 {
		b.WriteString("\nReturns:\n")
		for _, f := range r.Response {
			fmt.Fprintf(&b, "  %-28s %-14s %s\n", f.Name, f.Type, f.Desc)
		}
	}
	fmt.Fprintf(&b, "\nExample:\n  obs-cli %s", Kebab(r.Type))
	for i, f := range r.Fields {
		// required fields, plus the name of a name/uuid pair (one of them is needed)
		pair := f.Optional && i+1 < len(r.Fields) && r.Fields[i+1].Name == strings.TrimSuffix(f.Name, "Name")+"Uuid"
		if !f.Optional || pair {
			fmt.Fprintf(&b, " %s", example(f))
		}
	}
	b.WriteString("\n")
	return b.String()
}

func example(f Field) string {
	switch f.Type {
	case "Number":
		return f.Name + "=0"
	case "Boolean":
		return f.Name + "=true"
	case "Object", "Any":
		return f.Name + ":='{}'"
	}
	if strings.HasPrefix(f.Type, "Array") {
		return f.Name + ":='[]'"
	}
	return f.Name + "=..."
}

func (e *Event) Detail() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  (event, subscription: %s)\n\n%s\n", e.Type, e.Sub, e.Desc)
	for _, f := range e.Fields {
		fmt.Fprintf(&b, "  %-28s %-14s %s\n", f.Name, f.Type, f.Desc)
	}
	return b.String()
}

// Reference is a compact, LLM-friendly listing of every request.
func Reference() string {
	var b strings.Builder
	b.WriteString("## Requests (name arg:type, ? = optional, -> response fields)\n")
	for _, cat := range Categories() {
		fmt.Fprintf(&b, "\n### %s\n", cat)
		for _, r := range ByCategory(cat) {
			fmt.Fprintf(&b, "- %s  # %s\n", r.Signature(), firstLine(r.Desc))
		}
	}
	b.WriteString("\n## Events (obs-cli events [names...])\n")
	names := make([]string, len(Events))
	for i, e := range Events {
		names[i] = e.Type
	}
	b.WriteString(strings.Join(names, ", "))
	b.WriteString("\n")
	return b.String()
}
