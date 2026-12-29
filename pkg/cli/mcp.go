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
// an optional project scope, an optional pre-read refresh, and an
// optional column filter, mirroring `lazycloud list <noun>
// --project --refresh --filter`.
type mcpListInput struct {
	Project string `json:"project,omitempty" jsonschema:"scope the listing to one project; empty lists every cached project"`
	Refresh bool   `json:"refresh,omitempty" jsonschema:"re-fetch from the active cloud into the cache before reading"`
	Filter  string `json:"filter,omitempty" jsonschema:"keep rows matching the rendered columns: bare text matches any column, column:text matches one column, & joins terms; matching is a case-insensitive substring"`
}

// mcpGlobalListInput is the argument set of the global list tools
// (projects), which take no project scope.
type mcpGlobalListInput struct {
	Refresh bool   `json:"refresh,omitempty" jsonschema:"re-fetch from the active cloud into the cache before reading"`
	Filter  string `json:"filter,omitempty" jsonschema:"keep rows matching the rendered columns: bare text matches any column, column:text matches one column, & joins terms; matching is a case-insensitive substring"`
}

// mcpClusterListInput is the argument set of cluster-scoped list tools
// (workloads, nodepools).
type mcpClusterListInput struct {
	Project string `json:"project,omitempty" jsonschema:"scope to one project; empty lists every cached project"`
	Cluster string `json:"cluster,omitempty" jsonschema:"scope to one cluster; empty walks every cached cluster"`
	Refresh bool   `json:"refresh,omitempty" jsonschema:"re-fetch from the active cloud into the cache before reading"`
	Filter  string `json:"filter,omitempty" jsonschema:"keep rows matching the rendered columns: bare text matches any column, column:text matches one column, & joins terms; matching is a case-insensitive substring"`
}

// mcpZoneListInput is the argument set of the zone-scoped list tool
// (dns-records).
type mcpZoneListInput struct {
	Project string `json:"project,omitempty" jsonschema:"scope to one project; empty lists every cached project"`
	Zone    string `json:"zone,omitempty" jsonschema:"scope to one managed zone; empty walks every cached zone"`
	Refresh bool   `json:"refresh,omitempty" jsonschema:"re-fetch from the active cloud into the cache before reading"`
	Filter  string `json:"filter,omitempty" jsonschema:"keep rows matching the rendered columns: bare text matches any column, column:text matches one column, & joins terms; matching is a case-insensitive substring"`
}

// mcpBucketListInput is the argument set of the bucket-scoped list tool
// (bucket-iam).
type mcpBucketListInput struct {
	Project string `json:"project,omitempty" jsonschema:"scope to one project; empty lists every cached project"`
	Bucket  string `json:"bucket,omitempty" jsonschema:"scope to one bucket; empty walks every cached bucket"`
	Refresh bool   `json:"refresh,omitempty" jsonschema:"re-fetch from the active cloud into the cache before reading"`
	Filter  string `json:"filter,omitempty" jsonschema:"keep rows matching the rendered columns: bare text matches any column, column:text matches one column, & joins terms; matching is a case-insensitive substring"`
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
	for _, noun := range registryNouns(registry) {
		def := tableHeadersFor(d, noun, registry[noun])
		addMCPListTool(server, noun, def, d, stderr)
		addMCPGetTool(server, noun, def, d)
	}
	return server
}

// addMCPListTool registers list_<noun>: a cache read with optional
// refresh, the same scoping rules as `lazycloud list`, and the same
// column filter.
func addMCPListTool(server *mcp.Server, noun string, def resourceDef, d deps, stderr io.Writer) {
	list := func(project, scope, filter string, refresh bool) (*mcp.CallToolResult, any, error) {
		opts := Options{Project: project, Refresh: refresh, Filter: filter}
		if def.scopeFlag != "" {
			switch def.scopeFlag {
			case "cluster":
				opts.Cluster = scope
			case "zone":
				opts.Zone = scope
			case "bucket":
				opts.Bucket = scope
			}
			if scope != "" && project == "" {
				return nil, nil, fmt.Errorf("%s requires a project", def.scopeFlag)
			}
		} else if def.project == nil && project != "" {
			return nil, nil, fmt.Errorf("%s is global, project does not apply", noun)
		}
		cache, err := d.openCache()
		if err != nil {
			return nil, nil, fmt.Errorf("opening cache: %w", err)
		}
		defer cache.Close()
		if refresh {
			if err := refreshIfNeeded(def, opts, cache, stderr, d.saveViewUpdate); err != nil {
				return nil, nil, err
			}
		}
		items, err := listItems(def, opts, cache)
		if err != nil {
			return nil, nil, fmt.Errorf("reading cache: %w", err)
		}
		items, err = filterListItems(items, def, opts, noun)
		if err != nil {
			return nil, nil, err
		}
		result, err := mcpJSONResult(items)
		return result, nil, err
	}
	description := fmt.Sprintf("List %s from the local lazycloud cache as a JSON array with snake_case keys. Set refresh to true to re-fetch from the active cloud before reading. Set filter to keep rows matching the rendered columns: bare text matches any column, column:text matches one column, & joins terms.", noun)
	if def.scopeFlag != "" {
		description = fmt.Sprintf("List %s from the local lazycloud cache as a JSON array with snake_case keys, scoped by %s. Set refresh to true to re-fetch from the active cloud before reading. Set filter to keep rows matching the rendered columns: bare text matches any column, column:text matches one column, & joins terms.", noun, def.scopeFlag)
	}
	if def.scopeFlag == "cluster" {
		mcp.AddTool(server, &mcp.Tool{Name: "list_" + noun, Description: description},
			func(_ context.Context, _ *mcp.CallToolRequest, in mcpClusterListInput) (*mcp.CallToolResult, any, error) {
				return list(in.Project, in.Cluster, in.Filter, in.Refresh)
			})
		return
	}
	if def.scopeFlag == "zone" {
		mcp.AddTool(server, &mcp.Tool{Name: "list_" + noun, Description: description},
			func(_ context.Context, _ *mcp.CallToolRequest, in mcpZoneListInput) (*mcp.CallToolResult, any, error) {
				return list(in.Project, in.Zone, in.Filter, in.Refresh)
			})
		return
	}
	if def.scopeFlag == "bucket" {
		mcp.AddTool(server, &mcp.Tool{Name: "list_" + noun, Description: description},
			func(_ context.Context, _ *mcp.CallToolRequest, in mcpBucketListInput) (*mcp.CallToolResult, any, error) {
				return list(in.Project, in.Bucket, in.Filter, in.Refresh)
			})
		return
	}
	if def.project == nil {
		mcp.AddTool(server, &mcp.Tool{Name: "list_" + noun, Description: description},
			func(_ context.Context, _ *mcp.CallToolRequest, in mcpGlobalListInput) (*mcp.CallToolResult, any, error) {
				return list("", "", in.Filter, in.Refresh)
			})
		return
	}
	mcp.AddTool(server, &mcp.Tool{Name: "list_" + noun, Description: description},
		func(_ context.Context, _ *mcp.CallToolRequest, in mcpListInput) (*mcp.CallToolResult, any, error) {
			return list(in.Project, "", in.Filter, in.Refresh)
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
