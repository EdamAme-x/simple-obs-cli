package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/EdamAme-x/obs-mcp/internal/obs"
	"github.com/EdamAme-x/obs-mcp/internal/spec"
)

type requestIn struct {
	RequestType string         `json:"requestType" jsonschema:"obs-websocket request type, e.g. GetSceneList or SetCurrentProgramScene"`
	RequestData map[string]any `json:"requestData,omitempty" jsonschema:"request fields as documented by obs_docs"`
}

type docsIn struct {
	Query string `json:"query,omitempty" jsonschema:"request, event or category name; empty for the full compact reference"`
}

type shotIn struct {
	Source string `json:"source,omitempty" jsonschema:"scene or input name; default is the current program scene"`
	Width  int    `json:"width,omitempty" jsonschema:"scale to this width (8-4096); default 1280"`
}

// cmdMCP serves three tools over stdio. One generic request tool keeps the
// tool list small; obs_docs gives the model the protocol on demand.
func cmdMCP(g globals) error {
	s := mcp.NewServer(&mcp.Implementation{Name: "obs-cli", Version: getVersion()}, &mcp.ServerOptions{
		Instructions: "Controls OBS Studio via obs-websocket v5. Call obs_docs first to see available requests, then obs_request.",
	})

	with := func(ctx context.Context, fn func(*obs.Client) (*mcp.CallToolResult, error)) (*mcp.CallToolResult, any, error) {
		c, _, err := connect(ctx, g, obs.EventsNone)
		if err != nil {
			return nil, nil, err
		}
		defer c.Close()
		res, err := fn(c)
		return res, nil, err
	}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "obs_request",
		Description: "Send any obs-websocket v5 request to OBS and return its JSON response. See obs_docs for request types and fields.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in requestIn) (*mcp.CallToolResult, any, error) {
		typ := in.RequestType
		if r := spec.FindRequest(typ); r != nil {
			typ = r.Type
		}
		return with(ctx, func(c *obs.Client) (*mcp.CallToolResult, error) {
			var d any
			if len(in.RequestData) > 0 {
				d = in.RequestData
			}
			res, err := c.Call(ctx, typ, d)
			if err != nil {
				return nil, err
			}
			if img := imageContent(res); img != nil {
				return &mcp.CallToolResult{Content: []mcp.Content{img}}, nil
			}
			if len(res) == 0 {
				res = json.RawMessage(`{}`)
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(res)}}}, nil
		})
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "obs_docs",
		Description: "obs-websocket protocol docs. Empty query: compact list of all requests with fields. Otherwise details for a request, event or category.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in docsIn) (*mcp.CallToolResult, any, error) {
		text := docs(in.Query)
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "obs_screenshot",
		Description: "Return a screenshot of a scene or source (default: current program scene) so you can see the output.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in shotIn) (*mcp.CallToolResult, any, error) {
		return with(ctx, func(c *obs.Client) (*mcp.CallToolResult, error) {
			if in.Source == "" {
				var sc struct {
					Name string `json:"sceneName"`
				}
				if err := call(ctx, c, "GetCurrentProgramScene", nil, &sc); err != nil {
					return nil, err
				}
				in.Source = sc.Name
			}
			if in.Width == 0 {
				in.Width = 1280
			}
			res, err := c.Call(ctx, "GetSourceScreenshot", map[string]any{"sourceName": in.Source, "imageFormat": "png", "imageWidth": in.Width})
			if err != nil {
				return nil, err
			}
			img := imageContent(res)
			if img == nil {
				return nil, fmt.Errorf("no image returned")
			}
			return &mcp.CallToolResult{Content: []mcp.Content{img}}, nil
		})
	})

	return s.Run(context.Background(), &mcp.StdioTransport{})
}

func imageContent(res json.RawMessage) *mcp.ImageContent {
	var v struct {
		ImageData string `json:"imageData"`
	}
	if json.Unmarshal(res, &v) != nil || !strings.HasPrefix(v.ImageData, "data:") {
		return nil
	}
	head, b64, _ := strings.Cut(v.ImageData, ",")
	b, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil
	}
	mime := strings.TrimSuffix(strings.TrimPrefix(head, "data:"), ";base64")
	return &mcp.ImageContent{Data: b, MIMEType: mime}
}

func docs(q string) string {
	if q == "" {
		return spec.Reference()
	}
	if r := spec.FindRequest(q); r != nil {
		return r.Detail()
	}
	if e := spec.FindEvent(q); e != nil {
		return e.Detail()
	}
	if rs := spec.ByCategory(q); len(rs) > 0 {
		var b strings.Builder
		for _, r := range rs {
			b.WriteString(r.Signature() + "\n")
		}
		return b.String()
	}
	if s := spec.Suggest(q); len(s) > 0 {
		return "Matches: " + strings.Join(s, ", ")
	}
	return "No match. Call obs_docs with an empty query for the full list."
}
