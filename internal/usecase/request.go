package usecase

import (
	"github.com/EdamAme-x/simple-obs-cli/internal/domain/protocol"
)

// ResolvedRequest is a request type obs-cli will send.
type ResolvedRequest struct {
	Type string
	// Spec is nil when the protocol description does not know the request;
	// it is then sent as-is and OBS decides.
	Spec *protocol.Request
}

// ResolveRequest maps a CLI name to a request type: from the protocol
// description, else from the server's own request list, else by converting
// kebab/snake case to PascalCase. Unknown names are passed through.
func ResolveRequest(p *protocol.Protocol, available []string, name string) ResolvedRequest {
	if r, ok := p.Request(name); ok {
		return ResolvedRequest{Type: r.Type, Spec: r}
	}
	n := protocol.Normalize(name)
	for _, a := range available {
		if protocol.Normalize(a) == n {
			return ResolvedRequest{Type: a}
		}
	}
	return ResolvedRequest{Type: protocol.Pascal(name)}
}

// IsKnown reports whether the protocol description or the server knows name.
func IsKnown(p *protocol.Protocol, available []string, name string) bool {
	if _, ok := p.Request(name); ok {
		return true
	}
	n := protocol.Normalize(name)
	for _, a := range available {
		if protocol.Normalize(a) == n {
			return true
		}
	}
	return false
}
