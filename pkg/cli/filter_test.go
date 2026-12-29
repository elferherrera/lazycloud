package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// TestParseFilter covers term splitting: bare text, column:text, &
// joins, empty segments dropped, whitespace trimmed.
func TestParseFilter(t *testing.T) {
	got := parseFilter("web & zone:europe-west1 &  ")
	want := []filterTerm{
		{column: "", text: "web"},
		{column: "zone", text: "europe-west1"},
	}
	if len(got) != len(want) {
		t.Fatalf("parseFilter = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("term %d = %#v, want %#v", i, got[i], want[i])
		}
	}
}

// TestFilterColumnIndex covers header resolution: case-insensitive,
// snake_case accepted, miss returns -1.
func TestFilterColumnIndex(t *testing.T) {
	headers := []string{"Name", "Machine Type", "Status"}
	cases := []struct {
		name string
		want int
	}{
		{"name", 0},
		{"Name", 0},
		{"machine type", 1},
		{"machine_type", 1},
		{"MACHINE_TYPE", 1},
		{"status", 2},
		{"zone", -1},
		{"", -1},
	}
	for _, tt := range cases {
		if got := filterColumnIndex(tt.name, headers); got != tt.want {
			t.Errorf("filterColumnIndex(%q) = %d, want %d", tt.name, got, tt.want)
		}
	}
}

// TestFilterRowMatches covers matching against compiled terms: column
// terms hit their column, unresolved heads stay free text, empty text
// matches every row.
func TestFilterRowMatches(t *testing.T) {
	headers := []string{"Name", "Zone", "Status"}
	cells := []string{"web-01", "europe-west1-b", "RUNNING"}
	cases := []struct {
		filter string
		want   bool
	}{
		{"web", true},
		{"WEB", true},
		{"west", true},
		{"staging", false},
		{"zone:europe", true},
		{"zone:europe-west2", false},
		{"zone:", true},
		{"status:running", true},
		{"status:stopped", false},
		{"user:web@x.com", false},
		{"zone:europe&status:running", true},
		{"zone:europe&status:stopped", false},
		{"web&staging", false},
	}
	for _, tt := range cases {
		terms := compileFilter(parseFilter(tt.filter), headers)
		if got := filterRowMatches(cells, terms); got != tt.want {
			t.Errorf("filter %q: filterRowMatches = %v, want %v", tt.filter, got, tt.want)
		}
	}
	// A colon head that is not a column stays free text, so the whole
	// term — colon included — is matched against every cell.
	memberCells := []string{"user:web@x.com", "user", "roles/viewer"}
	terms := compileFilter(parseFilter("member:user:web@x.com"), headers)
	if !filterRowMatches(memberCells, terms) {
		t.Error("unresolved column head must fall back to free text")
	}
	if terms := compileFilter(parseFilter("name:user:web@x.com"), headers); !filterRowMatches(memberCells, terms) {
		t.Error("name column head must match its column")
	}
	if terms := compileFilter(parseFilter("zone:user:web@x.com"), headers); filterRowMatches(memberCells, terms) {
		t.Error("zone column head must not match another column's cell")
	}
}

// TestListFilterFreeText runs the e2e path: a bare --filter term
// matches any rendered column, case-insensitively.
func TestListFilterFreeText(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	runListTest(t, d, "list", "vms", "--project", "p1", "--refresh")
	if got := runListTest(t, d, "list", "vms", "--filter", "vm-01"); len(got) != 1 {
		t.Errorf("free-text hit = %d rows, want 1", len(got))
	}
	if got := runListTest(t, d, "list", "vms", "--filter", "VM-01"); len(got) != 1 {
		t.Errorf("free-text is not case-insensitive: %d rows, want 1", len(got))
	}
	if got := runListTest(t, d, "list", "vms", "--filter", "europe-west1-b"); len(got) != 1 {
		t.Errorf("zone hit = %d rows, want 1", len(got))
	}
	if got := runListTest(t, d, "list", "vms", "--filter", "staging"); len(got) != 0 {
		t.Errorf("miss = %d rows, want 0", len(got))
	}
}

// TestListFilterColumns covers column terms: header names and their
// snake_case forms, & joins, and misses returning zero rows.
func TestListFilterColumns(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	runListTest(t, d, "list", "vms", "--project", "p1", "--refresh")
	if got := runListTest(t, d, "list", "vms", "--filter", "zone:europe-west1-b"); len(got) != 1 {
		t.Errorf("column hit = %d rows, want 1", len(got))
	}
	if got := runListTest(t, d, "list", "vms", "--filter", "machine_type:e2-small"); len(got) != 1 {
		t.Errorf("snake_case column = %d rows, want 1", len(got))
	}
	if got := runListTest(t, d, "list", "vms", "--filter", "zone:europe-west1-b&status:RUNNING"); len(got) != 1 {
		t.Errorf("joined terms = %d rows, want 1", len(got))
	}
	if got := runListTest(t, d, "list", "vms", "--filter", "zone:europe-west1-b&status:STOPPED"); len(got) != 0 {
		t.Errorf("one miss in a join = %d rows, want 0", len(got))
	}
}

// TestListFilterColonValueStaysText covers the fallback: a colon head
// that is not a column keeps the term as free text, so IAM members
// filter as typed.
func TestListFilterColonValueStaysText(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	runListTest(t, d, "list", "iam", "--project", "p1", "--refresh")
	if got := runListTest(t, d, "list", "iam", "--filter", "user:x@example.com"); len(got) != 1 {
		t.Errorf("member value as text = %d rows, want 1", len(got))
	}
	if got := runListTest(t, d, "list", "iam", "--filter", "user:y@example.com"); len(got) != 0 {
		t.Errorf("member miss = %d rows, want 0", len(got))
	}
	if got := runListTest(t, d, "list", "iam", "--filter", "role:roles/viewer"); len(got) != 1 {
		t.Errorf("role:roles/viewer = %d rows, want 1", len(got))
	}
}

// TestListFilterUnscopedProjectColumn covers the unscoped list: the
// filter runs against the all-projects columns, Project included.
func TestListFilterUnscopedProjectColumn(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	runListTest(t, d, "list", "vms", "--project", "p1", "--refresh")
	if got := runListTest(t, d, "list", "vms", "--filter", "project:p1"); len(got) != 1 {
		t.Errorf("project column hit = %d rows, want 1", len(got))
	}
	if got := runListTest(t, d, "list", "vms", "--filter", "project:p2"); len(got) != 0 {
		t.Errorf("project column miss = %d rows, want 0", len(got))
	}
}

// TestListFilterScopedColumns covers the scoped lists: the filter runs
// against the scoped columns, Cluster included.
func TestListFilterScopedColumns(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	seedClusterScope(t, d)
	runListTest(t, d, "list", "workloads", "--project", "p1", "--cluster", "cluster-01", "--refresh")
	if got := runListTest(t, d, "list", "workloads", "--filter", "cluster:cluster-01&name:web"); len(got) != 1 {
		t.Errorf("scoped column hit = %d rows, want 1", len(got))
	}
	if got := runListTest(t, d, "list", "workloads", "--filter", "kind:statefulset"); len(got) != 0 {
		t.Errorf("scoped kind miss = %d rows, want 0", len(got))
	}
}

// TestListFilterTableFormat covers --filter with --table: the rows
// print through the same rendered cells the filter matched.
func TestListFilterTableFormat(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	runListTest(t, d, "list", "vms", "--project", "p1", "--refresh")
	stdout, stderr := new(bytes.Buffer), new(bytes.Buffer)
	args := []string{"lazycloud", "list", "vms", "--table", "--filter", "status:running"}
	if code := ExecuteDeps(args, stdout, stderr, d); code != exitOK {
		t.Fatalf("exit = %d; stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "vm-01") {
		t.Errorf("--table must keep the matching row, got:\n%s", stdout.String())
	}
}

// TestFilterFlagValidation covers the flag contract: a value is
// required, and get rejects --filter.
func TestFilterFlagValidation(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"list", "vms", "--filter"}, "--filter requires a value"},
		{[]string{"get", "vms", "p1/europe-west1-b/vm-01", "--filter", "web"}, "--filter is only valid for list"},
	}
	for _, tt := range cases {
		d, _, _ := testDeps(t, fixedFetchers())
		stdout, stderr := new(bytes.Buffer), new(bytes.Buffer)
		if code := ExecuteDeps(append([]string{"lazycloud"}, tt.args...), stdout, stderr, d); code != exitUsage {
			t.Errorf("%v: exit = %d, want 1", tt.args, code)
		}
		if !strings.Contains(stderr.String(), tt.want) {
			t.Errorf("%v: stderr = %q, want %q", tt.args, stderr.String(), tt.want)
		}
	}
}

// TestListFilterEmptyResultIsOK pins the output contract: a filter that
// matches nothing prints an empty JSON array with exit 0.
func TestListFilterEmptyResultIsOK(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	runListTest(t, d, "list", "vms", "--project", "p1", "--refresh")
	stdout, stderr := new(bytes.Buffer), new(bytes.Buffer)
	args := []string{"lazycloud", "list", "vms", "--filter", "no-such-vm"}
	if code := ExecuteDeps(args, stdout, stderr, d); code != exitOK {
		t.Fatalf("exit = %d; stderr: %s", code, stderr.String())
	}
	var got []map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("stdout not JSON: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("rows = %d, want 0", len(got))
	}
}