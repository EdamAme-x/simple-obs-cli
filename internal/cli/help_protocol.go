package cli

import (
	"fmt"
	"strings"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/protocol"
)

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}

// signature renders e.g. "set-input-mute inputName?:str inputUuid?:str inputMuted:bool -> {}".
func signature(r *protocol.Request) string {
	var b strings.Builder
	b.WriteString(protocol.Kebab(r.Type))
	for _, f := range r.Fields {
		opt := ""
		if f.Optional {
			opt = "?"
		}
		fmt.Fprintf(&b, " %s%s:%s", f.Name, opt, protocol.ShortType(f.Type))
	}
	b.WriteString(" -> {")
	for i, f := range r.Response {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%s:%s", f.Name, protocol.ShortType(f.Type))
	}
	b.WriteString("}")
	return b.String()
}

func example(r *protocol.Request) string {
	var b strings.Builder
	b.WriteString("obs-cli " + protocol.Kebab(r.Type))
	for i, f := range r.Fields {
		// required fields, plus the name of a name/uuid pair (one of the two is needed)
		pair := f.Optional && i+1 < len(r.Fields) && r.Fields[i+1].Name == strings.TrimSuffix(f.Name, "Name")+"Uuid"
		if !f.Optional || pair {
			b.WriteString(" " + exampleArg(f))
		}
	}
	return b.String()
}

func exampleArg(f protocol.Field) string {
	switch t := f.Type; {
	case t == "Number":
		return f.Name + "=0"
	case t == "Boolean":
		return f.Name + "=true"
	case t == "Object" || t == "Any":
		return f.Name + ":='{}'"
	case strings.HasPrefix(t, "Array"):
		return f.Name + ":='[]'"
	}
	return f.Name + "=..."
}

func requestDetail(r *protocol.Request) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  (%s, category: %s, since obs-websocket %s)\n\n%s\n", protocol.Kebab(r.Type), r.Type, r.Category, r.Since, strings.TrimSpace(r.Description))
	if r.Deprecated {
		b.WriteString("\nDeprecated.\n")
	}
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
			if f.Restrictions != nil && *f.Restrictions != "" {
				extra = " [" + *f.Restrictions + "]"
			}
			fmt.Fprintf(&b, "  %-28s %-14s %s (%s)%s\n", f.Name, f.Type, f.Description, req, extra)
		}
	}
	if len(r.Response) > 0 {
		b.WriteString("\nReturns:\n")
		for _, f := range r.Response {
			fmt.Fprintf(&b, "  %-28s %-14s %s\n", f.Name, f.Type, f.Description)
		}
	}
	b.WriteString("\nExample:\n  " + example(r) + "\n")
	return b.String()
}

func eventDetail(e *protocol.Event) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  (event, category: %s, subscription: %s)\n\n%s\n", e.Type, e.Category, e.Subscription, strings.TrimSpace(e.Description))
	if len(e.Fields) > 0 {
		b.WriteString("\nData:\n")
		for _, f := range e.Fields {
			fmt.Fprintf(&b, "  %-28s %-14s %s\n", f.Name, f.Type, f.Description)
		}
	}
	fmt.Fprintf(&b, "\nExample:\n  obs-cli events %s\n", e.Type)
	return b.String()
}

func requestList(p *protocol.Protocol, width int) string {
	var b strings.Builder
	for _, cat := range p.Categories() {
		fmt.Fprintf(&b, "  %s:\n", cat)
		line := "   "
		for _, r := range p.ByCategory(cat) {
			n := " " + protocol.Kebab(r.Type)
			if len(line)+len(n) > width {
				b.WriteString(line + "\n")
				line = "   "
			}
			line += n
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

func signatures(p *protocol.Protocol, cat string) string {
	var b strings.Builder
	for _, r := range p.ByCategory(cat) {
		fmt.Fprintf(&b, "- %s  # %s\n", signature(&r), firstLine(r.Description))
	}
	return b.String()
}

// requestJSON is the machine-readable form of a request's help.
func requestJSON(r *protocol.Request) map[string]any {
	return map[string]any{
		"name": protocol.Kebab(r.Type), "requestType": r.Type, "category": r.Category,
		"description": r.Description, "since": r.Since, "deprecated": r.Deprecated,
		"fields": r.Fields, "response": r.Response, "example": example(r), "signature": signature(r),
	}
}
