package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// mcpListInput is the argument set of every project-scoped list tool:
// an optional project scope and an optional pre-read refresh, mirroring
// `lazycloud list <noun> --project --refresh`.
type mcpListInput struct {
	Project string `json:"project,omitempty" jsonschema:"scope the listing to one project; empty lists every cached project"`
	Refresh bool   `json:"refresh,omitempty" jsonschema:"re-fetch from the active cloud into the cache before reading"`
}

// mcpGlobalListInput is the argument set of the global list tools
// (projects), which take no project scope.
type mcpGlobalListInput struct {
	Refresh bool `json:"refresh,omitempty" jsonschema:"re-fetch from the active cloud into the cache before reading"`
}

// mcpGetInput is the argument set of every get tool: the
// slash-separated selector, same shape as the CLI's positional
// selector.
type mcpGetInput struct {
	Selector string `json:"selector" jsonschema:"slash-separated resource selector, e.g. project/zone/name"`
}

// runMCP serves the MCP tool set over stdio until the client
// disconnects. The protocol owns stdout; diagnostics go to stderr.
// EOF on the input side is a clean client exit, not a failure.
func runMCP(args []string, stderr io.Writer, d deps) int {
	if len(args) > 2 {
		return usageErr(stderr, "mcp takes no arguments")
	}
	in, out := d.mcpStreams()
	server := newMCPServer(d, stderr)
	if err := server.Run(context.Background(), &mcp.IOTransport{Reader: in, Writer: out}); err != nil && !errors.Is(err, io.EOF) {
		fmt.Fprintf(stderr, "error serving mcp: %v\n", err)
		return exitError
	}
	return exitOK
}

// newMCPServer builds the MCP server and its tool set from the same
// registry behind the list and get subcommands, so both surfaces
// expose the same resources, selectors, and snake_case JSON edge. One
// list and one get tool per registry noun.
func newMCPServer(d deps, stderr io.Writer) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "lazycloud", Version: d.version}, nil)
	registry := defaultRegistry(d.fetchers)
	for _, noun := range resourceNouns {
		def := registry[noun]
		addMCPListTool(server, noun, def, d, stderr)
		addMCPGetTool(server, noun, def, d)
	}
	return server
}

// addMCPListTool registers list_<noun>: a cache read with optional
// refresh and the same project scoping rules as `lazycloud list`.
func addMCPListTool(server *mcp.Server, noun string, def resourceDef, d deps, stderr io.Writer) {
	// The global noun's input schema already rejects a project argument
	// at validation time; this check is the fallback if a noun's inputs
	// ever drift from its scoping.
	list := func(project string, refresh bool) (*mcp.CallToolResult, any, error) {
		if def.project == nil && project != "" {
			return nil, nil, fmt.Errorf("%s is global, project does not apply", noun)
		}
		cache, err := d.openCache()
		if err != nil {
			return nil, nil, fmt.Errorf("opening cache: %w", err)
		}
		defer cache.Close()
		if refresh {
			if err := refreshIfNeeded(def, project, cache, stderr, d.saveViewUpdate); err != nil {
				return nil, nil, err
			}
		}
		items, err := listItems(def, project, cache)
		if err != nil {
			return nil, nil, fmt.Errorf("reading cache: %w", err)
		}
		result, err := mcpJSONResult(items)
		return result, nil, err
	}
	description := fmt.Sprintf("List %s from the local lazycloud cache as a JSON array with snake_case keys. Set refresh to true to re-fetch from the active cloud before reading.", noun)
	if def.project == nil {
		mcp.AddTool(server, &mcp.Tool{Name: "list_" + noun, Description: description},
			func(_ context.Context, _ *mcp.CallToolRequest, in mcpGlobalListInput) (*mcp.CallToolResult, any, error) {
				return list("", in.Refresh)
			})
		return
	}
	mcp.AddTool(server, &mcp.Tool{Name: "list_" + noun, Description: description},
		func(_ context.Context, _ *mcp.CallToolRequest, in mcpListInput) (*mcp.CallToolResult, any, error) {
			return list(in.Project, in.Refresh)
		})
}

// addMCPGetTool registers get_<noun>: one cached resource by selector,
// with the same selector shapes and not-found semantics as
// `lazycloud get`.
func addMCPGetTool(server *mcp.Server, noun string, def resourceDef, d deps) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_" + noun,
		Description: fmt.Sprintf("Read one %s from the local lazycloud cache by selector (%s) as JSON with snake_case keys.", noun, def.selectorHint),
	}, func(_ context.Context, _ *mcp.CallToolRequest, in mcpGetInput) (*mcp.CallToolResult, any, error) {
		sel := strings.Split(in.Selector, "/")
		cache, err := d.openCache()
		if err != nil {
			return nil, nil, fmt.Errorf("opening cache: %w", err)
		}
		defer cache.Close()
		item, err := def.get(cache, sel)
		if err != nil {
			if errors.Is(err, errBadSelector) {
				return nil, nil, fmt.Errorf("bad selector %q, expected %s", in.Selector, def.selectorHint)
			}
			return nil, nil, fmt.Errorf("get: %w", err)
		}
		if item == nil {
			return nil, nil, fmt.Errorf("%s %s not found", noun, in.Selector)
		}
		result, err := mcpJSONResult(item)
		return result, nil, err
	})
}

// mcpJSONResult renders v through the CLI's snake_case edge and wraps
// the JSON text as the tool result's content, so MCP clients see the
// same stable schema the --json format prints.
func mcpJSONResult(v any) (*mcp.CallToolResult, error) {
	encoded, err := json.Marshal(snakeValue(v))
	if err != nil {
		return nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(encoded)}}}, nil
}
