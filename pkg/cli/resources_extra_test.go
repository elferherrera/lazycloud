package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// runListTest runs one list invocation and decodes its JSON output,
// the harness for the per-noun registry tests.
func runListTest(t *testing.T, d deps, args ...string) []map[string]any {
	t.Helper()
	stdout := new(bytes.Buffer)
	stderr := new(bytes.Buffer)
	if code := ExecuteDeps(append([]string{"lazycloud"}, args...), stdout, stderr, d); code != exitOK {
		t.Fatalf("exit = %d; stderr: %s", code, stderr.String())
	}
	var got []map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("stdout not JSON: %v\nstdout: %s", err, stdout.String())
	}
	return got
}

func TestListOptionalNouns(t *testing.T) {
	cases := []struct {
		noun string
		args []string
		row  map[string]any
	}{
		{"ips", []string{"--project", "p1", "--refresh"}, map[string]any{"name": "ip-01", "address": "34.10.1.1"}},
		{"peerings", []string{"--project", "p1", "--refresh"}, map[string]any{"name": "peer-to-prod", "peer_project": "prod"}},
		{"routes", []string{"--project", "p1", "--refresh"}, map[string]any{"name": "route-01", "next_hop": "10.0.0.1"}},
		{"firewalls", []string{"--project", "p1", "--refresh"}, map[string]any{"name": "fw-01", "action": "allow tcp:443"}},
		{"dns-zones", []string{"--project", "p1", "--refresh"}, map[string]any{"name": "zone-01", "dns_name": "example.com."}},
		{"cloud-routers", []string{"--project", "p1", "--refresh"}, map[string]any{"name": "router-01", "bgpasn": float64(65001)}},
		{"vpns", []string{"--project", "p1", "--refresh"}, map[string]any{"name": "vpn-01", "type": "ha"}},
		{"instance-groups", []string{"--project", "p1", "--refresh"}, map[string]any{"name": "ig-01", "size": float64(2)}},
		{"reservations", []string{"--project", "p1", "--refresh"}, map[string]any{"name": "res-01", "count": float64(3)}},
		{"images", []string{"--project", "p1", "--refresh"}, map[string]any{"name": "img-01", "family": "app-base"}},
		{"instance-templates", []string{"--project", "p1", "--refresh"}, map[string]any{"name": "tpl-01", "machine_type": "e2-small"}},
		{"snapshots", []string{"--project", "p1", "--refresh"}, map[string]any{"name": "snap-01", "source_disk": "disk-01"}},
		{"roles", []string{"--project", "p1", "--refresh"}, map[string]any{"name": "role-01", "stage": "GA"}},
	}
	for _, tt := range cases {
		d, _, _ := testDeps(t, fixedFetchers())
		got := runListTest(t, d, append([]string{"list", tt.noun}, tt.args...)...)
		if len(got) != 1 {
			t.Errorf("%s: got %d rows, want 1", tt.noun, len(got))
			continue
		}
		for key, want := range tt.row {
			if got[0][key] != want {
				t.Errorf("%s: %s = %v, want %v", tt.noun, key, got[0][key], want)
			}
		}
	}
}

func TestListLBsRefreshesWholeChain(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	got := runListTest(t, d, "list", "lbs", "--project", "p1", "--refresh")
	// Endpoint forwarding rules are LB rows too, the same rows the
	// TUI's lbs view lists; the chain refresh still wrote all four
	// tables behind them.
	if len(got) != 2 {
		t.Fatalf("lbs = %d rows, want 2 (lb + psc endpoint)", len(got))
	}
	if got[0]["name"] != "lb-01" || got[0]["target_kind"] != "targetHttpsProxy" {
		t.Errorf("row 0 = %v, want lb-01 through its https proxy", got[0])
	}
}

func TestListPSCBothSides(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	got := runListTest(t, d, "list", "psc", "--project", "p1", "--refresh")
	if len(got) != 2 {
		t.Fatalf("psc = %d rows, want 2 (attachment + endpoint)", len(got))
	}
	if got[0]["name"] != "sa-01" {
		t.Errorf("row 0 = %v, want the attachment", got[0])
	}
	if got[1]["name"] != "psc-endpoint-01" || got[1]["target_kind"] != "serviceAttachments" {
		t.Errorf("row 1 = %v, want the endpoint forwarding rule", got[1])
	}
}

func TestPublicImagesWalksPublicProjects(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	got := runListTest(t, d, "list", "public-images", "--refresh")
	if len(got) == 0 {
		t.Fatal("public-images = 0 rows, want the walked public projects")
	}
	for _, row := range got {
		if row["name"] != "img-01" {
			t.Errorf("public image = %v, want img-01", row)
		}
		project, _ := row["project_id"].(string)
		if !strings.HasPrefix(project, "") || project == "p1" {
			t.Errorf("public image project = %q, want a public project", project)
		}
	}
	// The images noun excludes the public projects.
	custom := runListTest(t, d, "list", "images")
	for _, row := range custom {
		if row["project_id"] == got[0]["project_id"] {
			t.Errorf("images must exclude public projects, found %v", row)
		}
	}
}

func TestGetOptionalNouns(t *testing.T) {
	cases := []struct {
		noun string
		sel  string
		key  string
		want any
	}{
		{"ips", "p1/ip-01/34.10.1.1", "address", "34.10.1.1"},
		{"lbs", "p1/europe-west1/lb-01", "scheme", "EXTERNAL_MANAGED"},
		{"snapshots", "p1/snap-01", "source_disk", "disk-01"},
		{"roles", "p1/role-01", "title", "Role 01"},
		{"psc", "p1/europe-west1/sa-01", "target_service", "svc.example.com"},
	}
	for _, tt := range cases {
		d, _, _ := testDeps(t, fixedFetchers())
		runListTest(t, d, "list", tt.noun, "--project", "p1", "--refresh")
		stdout, stderr := new(bytes.Buffer), new(bytes.Buffer)
		args := []string{"lazycloud", "get", tt.noun, tt.sel}
		if code := ExecuteDeps(args, stdout, stderr, d); code != exitOK {
			t.Errorf("get %s: exit code %d; stderr: %s", tt.noun, code, stderr.String())
			continue
		}
		var got map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
			t.Errorf("get %s: stdout not JSON: %v", tt.noun, err)
			continue
		}
		if got[tt.key] != tt.want {
			t.Errorf("get %s: %s = %v, want %v", tt.noun, tt.key, got[tt.key], tt.want)
		}
	}
}

func seedClusterScope(t *testing.T, d deps) {
	t.Helper()
	runListTest(t, d, "list", "clusters", "--project", "p1", "--refresh")
}

func TestListWorkloadsClusterScope(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	seedClusterScope(t, d)
	got := runListTest(t, d, "list", "workloads", "--project", "p1", "--cluster", "cluster-01", "--refresh")
	if len(got) != 1 || got[0]["name"] != "web" {
		t.Fatalf("workloads = %v, want one web row", got)
	}
	if got[0]["cluster"] != "cluster-01" {
		t.Errorf("cluster = %v, want cluster-01", got[0]["cluster"])
	}
	// Without the cluster flag the list walks every cached cluster.
	got = runListTest(t, d, "list", "workloads", "--project", "p1")
	if len(got) != 1 {
		t.Errorf("unscoped workloads = %d rows, want the cached cluster's", len(got))
	}
}

func TestListNodePoolsFlattenClusters(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	seedClusterScope(t, d)
	got := runListTest(t, d, "list", "nodepools", "--project", "p1", "--cluster", "cluster-01", "--refresh")
	if len(got) != 2 {
		t.Fatalf("nodepools = %v, want the cluster's two pools", got)
	}
	if got[0]["name"] != "pool-1" || got[0]["node_count"] != float64(1) {
		t.Errorf("pool 1 = %v, want pool-1 with its live node count", got[0])
	}
}

func TestListDNSRecordsZoneScope(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	seedClusterScope(t, d)
	got := runListTest(t, d, "list", "dns-records", "--project", "p1", "--zone", "zone-01", "--refresh")
	if len(got) != 1 || got[0]["name"] != "app.example.com." {
		t.Fatalf("dns-records = %v, want the seeded A record", got)
	}
	stdout, stderr := new(bytes.Buffer), new(bytes.Buffer)
	args := []string{"lazycloud", "get", "dns-records", "p1/zone-01/app.example.com./A"}
	if code := ExecuteDeps(args, stdout, stderr, d); code != exitOK {
		t.Fatalf("get dns-records: exit %d; stderr: %s", code, stderr.String())
	}
}

func TestListBucketIAMBucketScope(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	seedClusterScope(t, d)
	got := runListTest(t, d, "list", "bucket-iam", "--project", "p1", "--bucket", "bucket-01", "--refresh")
	if len(got) != 1 || got[0]["role"] != "roles/storage.objectViewer" {
		t.Fatalf("bucket-iam = %v, want one objectViewer binding", got)
	}
	stdout, stderr := new(bytes.Buffer), new(bytes.Buffer)
	sel := "p1/bucket-01/user:x@example.com/roles/storage.objectViewer"
	if code := ExecuteDeps([]string{"lazycloud", "get", "bucket-iam", sel}, stdout, stderr, d); code != exitOK {
		t.Fatalf("get bucket-iam: exit %d; stderr: %s", code, stderr.String())
	}
}

func TestScopedRefreshNeedsCachedScopes(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	stdout, stderr := new(bytes.Buffer), new(bytes.Buffer)
	args := []string{"lazycloud", "list", "workloads", "--refresh"}
	if code := ExecuteDeps(args, stdout, stderr, d); code != exitError {
		t.Errorf("exit = %d, want 3 (no cached clusters to refresh against)", code)
	}
	if !strings.Contains(stderr.String(), "lazycloud list clusters --refresh") {
		t.Errorf("stderr = %q, want the refresh-the-owner hint", stderr.String())
	}
}

func TestScopeFlagValidation(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"list", "vms", "--project", "p1", "--cluster", "c"}, "--cluster does not apply to vms"},
		{[]string{"list", "workloads", "--cluster", "c"}, "--cluster requires --project"},
		{[]string{"list", "workloads", "--project", "p1", "--zone", "z"}, "--zone does not apply to workloads"},
		{[]string{"list", "dns-records", "--bucket", "b"}, "--bucket does not apply to dns-records"},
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

func TestGetWorkloadFivePartSelector(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	seedClusterScope(t, d)
	runListTest(t, d, "list", "workloads", "--project", "p1", "--cluster", "cluster-01", "--refresh")
	stdout, stderr := new(bytes.Buffer), new(bytes.Buffer)
	sel := "p1/cluster-01/deployment/default/web"
	if code := ExecuteDeps([]string{"lazycloud", "get", "workloads", sel}, stdout, stderr, d); code != exitOK {
		t.Fatalf("exit = %d; stderr: %s", code, stderr.String())
	}
	var got map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("stdout not JSON: %v", err)
	}
	if got["replicas"] != "2/2" {
		t.Errorf("replicas = %v, want 2/2", got["replicas"])
	}
}

func TestUnscopedListTableHasProjectColumn(t *testing.T) {
	d, _, _ := testDeps(t, fixedFetchers())
	runListTest(t, d, "list", "ips", "--project", "p1", "--refresh")
	stdout, stderr := new(bytes.Buffer), new(bytes.Buffer)
	if code := ExecuteDeps([]string{"lazycloud", "list", "ips", "--table"}, stdout, stderr, d); code != exitOK {
		t.Fatalf("exit = %d; stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Project") {
		t.Errorf("unscoped --table must carry the Project column, got:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "ip-01") {
		t.Errorf("--table must carry the row, got:\n%s", stdout.String())
	}
}
