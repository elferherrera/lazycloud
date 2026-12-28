package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/elferherrera/lazycloud/pkg/providers"
)

// mcpSession starts the server built from d on an in-memory transport
// and connects a client session, the harness for tool-level tests.
func mcpSession(t *testing.T, d deps) *mcp.ClientSession {
	t.Helper()
	server := newMCPServer(d, io.Discard)
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	go func() {
		_ = server.Run(context.Background(), serverTransport)
	}()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatalf("connecting mcp session: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// callMCPTool invokes one tool and fails the test on protocol errors;
// tool-level failures surface as a result with IsError, which the
// caller asserts.
func callMCPTool(t *testing.T, session *mcp.ClientSession, name string, args any) *mcp.CallToolResult {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("calling %s: %v", name, err)
	}
	return result
}

// mcpResultJSON decodes the tool result's text content, the snake_case
// JSON array or object every tool returns.
func mcpResultJSON(t *testing.T, result *mcp.CallToolResult) any {
	t.Helper()
	if result.IsError {
		t.Fatalf("tool errored: %s", mcpResultText(result))
	}
	var v any
	if err := json.Unmarshal([]byte(mcpResultText(result)), &v); err != nil {
		t.Fatalf("result is not JSON: %v\ntext: %s", err, mcpResultText(result))
	}
	return v
}

func mcpResultText(result *mcp.CallToolResult) string {
	if len(result.Content) == 0 {
		return ""
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		return ""
	}
	return text.Text
}

func TestMCPServerRegistersRegistryTools(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	session := mcpSession(t, d)
	result, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("listing tools: %v", err)
	}
	got := make([]string, len(result.Tools))
	for i, tool := range result.Tools {
		got[i] = tool.Name
	}
	want := []string{
		"get_buckets", "get_clusters", "get_disks", "get_iam", "get_networks",
		"get_projects", "get_serviceaccounts", "get_vms",
		"list_buckets", "list_clusters", "list_disks", "list_iam", "list_networks",
		"list_projects", "list_serviceaccounts", "list_vms",
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("tool names = %v, want %v", got, want)
	}
}

func TestMCPServerReportsVersion(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	d = withVersion(d, "v9.9.9")
	session := mcpSession(t, d)
	if got := session.InitializeResult().ServerInfo.Version; got != "v9.9.9" {
		t.Errorf("server version = %q, want v9.9.9", got)
	}
}

func TestMCPListProjectsRefresh(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	session := mcpSession(t, d)
	result := callMCPTool(t, session, "list_projects", map[string]any{"refresh": true})
	got, ok := mcpResultJSON(t, result).([]any)
	if !ok || len(got) != 1 {
		t.Fatalf("projects = %v, want one row", mcpResultText(result))
	}
	row := got[0].(map[string]any)
	if row["project_id"] != "p1" {
		t.Errorf("project_id = %v, want p1", row["project_id"])
	}
}

func TestMCPListProjectsRejectsProjectScope(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	session := mcpSession(t, d)
	result := callMCPTool(t, session, "list_projects", map[string]any{"project": "p1"})
	if !result.IsError {
		t.Fatalf("expected error, got %s", mcpResultText(result))
	}
	if !strings.Contains(mcpResultText(result), "project") {
		t.Errorf("error text %q missing the rejected argument name", mcpResultText(result))
	}
}

func TestMCPListVMsScopedRefresh(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	session := mcpSession(t, d)
	result := callMCPTool(t, session, "list_vms", map[string]any{"project": "p1", "refresh": true})
	got, ok := mcpResultJSON(t, result).([]any)
	if !ok || len(got) != 1 {
		t.Fatalf("vms = %v, want one row", mcpResultText(result))
	}
	row := got[0].(map[string]any)
	if row["name"] != "vm-01" {
		t.Errorf("name = %v, want vm-01", row["name"])
	}
	if row["machine_type"] != "e2-small" {
		t.Errorf("machine_type = %v, want e2-small", row["machine_type"])
	}
}

func TestMCPListVMsEmptyCache(t *testing.T) {
	d, _, _ := testDeps(t, Fetchers{})
	session := mcpSession(t, d)
	result := callMCPTool(t, session, "list_vms", nil)
	got, ok := mcpResultJSON(t, result).([]any)
	if !ok || len(got) != 0 {
		t.Errorf("vms = %s, want []", mcpResultText(result))
	}
}

func TestMCPGetVM(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	session := mcpSession(t, d)
	callMCPTool(t, session, "list_vms", map[string]any{"project": "p1", "refresh": true})
	result := callMCPTool(t, session, "get_vms", map[string]any{"selector": "p1/europe-west1-b/vm-01"})
	row, ok := mcpResultJSON(t, result).(map[string]any)
	if !ok {
		t.Fatalf("vm = %s, want an object", mcpResultText(result))
	}
	if row["name"] != "vm-01" {
		t.Errorf("name = %v, want vm-01", row["name"])
	}
	if row["zone"] != "europe-west1-b" {
		t.Errorf("zone = %v, want europe-west1-b", row["zone"])
	}
}

func TestMCPGetVMNotFound(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	session := mcpSession(t, d)
	callMCPTool(t, session, "list_vms", map[string]any{"project": "p1", "refresh": true})
	result := callMCPTool(t, session, "get_vms", map[string]any{"selector": "p1/europe-west1-b/nope"})
	if !result.IsError {
		t.Fatalf("expected error, got %s", mcpResultText(result))
	}
	if !strings.Contains(mcpResultText(result), "not found") {
		t.Errorf("error text %q missing the not-found wording", mcpResultText(result))
	}
}

func TestMCPGetVMBadSelector(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	session := mcpSession(t, d)
	result := callMCPTool(t, session, "get_vms", map[string]any{"selector": "p1"})
	if !result.IsError {
		t.Fatalf("expected error, got %s", mcpResultText(result))
	}
	if !strings.Contains(mcpResultText(result), "project/name or project/zone/name") {
		t.Errorf("error text %q missing the selector hint", mcpResultText(result))
	}
}

func TestMCPListRefreshWithoutCachedProjects(t *testing.T) {
	d, _, _ := testDeps(t, Fetchers{})
	session := mcpSession(t, d)
	result := callMCPTool(t, session, "list_vms", map[string]any{"refresh": true})
	if !result.IsError {
		t.Fatalf("expected error, got %s", mcpResultText(result))
	}
	if !strings.Contains(mcpResultText(result), "no projects in cache") {
		t.Errorf("error text %q missing the cache fix hint", mcpResultText(result))
	}
}

func TestMCPPartialRefreshReportsFailures(t *testing.T) {
	fetchers := fixedFetchers()
	fetchers.VMs = func(string) ([]providers.VM, error) {
		return nil, errors.New("boom")
	}
	d, _, _ := testDeps(t, fetchers)
	session := mcpSession(t, d)
	callMCPTool(t, session, "list_projects", map[string]any{"refresh": true})
	result := callMCPTool(t, session, "list_vms", map[string]any{"refresh": true})
	if !result.IsError {
		t.Fatalf("expected error, got %s", mcpResultText(result))
	}
	if !strings.Contains(mcpResultText(result), "p1") || !strings.Contains(mcpResultText(result), "boom") {
		t.Errorf("error text %q missing the per-project target or cause", mcpResultText(result))
	}
}

func TestRunMCPExitsCleanlyOnClientDisconnect(t *testing.T) {
	d, _, _ := testDeps(t, Fetchers{})
	inReader, inWriter := io.Pipe()
	outReader, outWriter := io.Pipe()
	d.mcpStreams = func() (io.ReadCloser, io.WriteCloser) { return inReader, outWriter }
	go io.Copy(io.Discard, outReader)
	done := make(chan int)
	go func() {
		done <- ExecuteDeps([]string{"lazycloud", "mcp"}, new(bytes.Buffer), new(bytes.Buffer), d)
	}()
	if err := inWriter.Close(); err != nil {
		t.Fatalf("closing client side: %v", err)
	}
	if code := <-done; code != exitOK {
		t.Errorf("exit = %d, want 0 after client disconnect", code)
	}
}

func TestRunMCPRejectsArguments(t *testing.T) {
	d, stdout, stderr := testDeps(t, Fetchers{})
	if code := ExecuteDeps([]string{"lazycloud", "mcp", "extra"}, stdout, stderr, d); code != exitUsage {
		t.Errorf("exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "mcp takes no arguments") {
		t.Errorf("stderr = %q, want the usage message", stderr.String())
	}
}

func TestExecuteMCPThroughCloudResolution(t *testing.T) {
	stdout, stderr := new(bytes.Buffer), new(bytes.Buffer)
	code := Execute([]string{"lazycloud", "mcp", "--bogus"}, stdout, stderr, "test")
	if code != exitUsage {
		t.Errorf("exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "mcp takes no arguments") {
		t.Errorf("stderr = %q, want the usage message", stderr.String())
	}
}

// withVersion sets the version the mcp server reports, the field the
// production path fills from the build version.
func withVersion(d deps, version string) deps {
	d.version = version
	return d
}
