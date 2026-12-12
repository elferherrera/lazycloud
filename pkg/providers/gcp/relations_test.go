package gcp

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/elferherrera/lazycloud/pkg/providers"
)

// seedCache builds a cache with one small world: a VM attached to a
// disk and a SA on a subnet of a network, plus the firewall and route
// scoped by that network, and one IAM binding for the SA. Every
// resolver test walks this same world so the assertions stay short.
func seedCache(t *testing.T) *providers.Cache {
	t.Helper()
	cache, err := providers.NewCacheAt(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatalf("NewCacheAt() error = %v", err)
	}
	t.Cleanup(func() { cache.Close() })

	const project = "proj-1"
	vm := providers.VM{
		ProjectID: project,
		Name:      "web-1",
		Zone:      "europe-west1-b",
		Interfaces: []providers.VMInterface{{
			Network:    "projects/proj-1/global/networks/default",
			Subnetwork: "projects/proj-1/regions/europe-west1/subnetworks/main",
		}},
		BootDisk: &providers.VMDisk{Name: "web-1-boot"},
		DataDisks: []providers.VMDisk{
			{Name: "data-1"},
			{Name: "data-2"},
		},
		ServiceAccounts: []providers.VMServiceAccount{{Email: "runner@proj-1.iam.gserviceaccount.com"}},
	}
	if err := cache.SaveVMs(project, []providers.VM{vm}); err != nil {
		t.Fatalf("SaveVMs() error = %v", err)
	}
	disks := []providers.Disk{
		{ProjectID: project, Name: "web-1-boot", Zone: "europe-west1-b"},
		{ProjectID: project, Name: "data-1", Zone: "europe-west1-b", Users: []string{
			"projects/proj-1/zones/europe-west1-b/instances/web-1",
		}},
		{ProjectID: project, Name: "data-2", Zone: "europe-west1-b", SourceImage: "projects/proj-1/global/images/debian-12"},
	}
	if err := cache.SaveDisks(project, disks); err != nil {
		t.Fatalf("SaveDisks() error = %v", err)
	}
	if err := cache.SaveNetworks(project,
		[]providers.Network{{ProjectID: project, Name: "default"}},
		[]providers.Subnetwork{{ProjectID: project, Name: "main", Region: "europe-west1", Network: "projects/proj-1/global/networks/default"}},
	); err != nil {
		t.Fatalf("SaveNetworks() error = %v", err)
	}
	if err := cache.SaveFirewallRules(project, []providers.FirewallRule{
		{ProjectID: project, Name: "allow-ssh", Network: "projects/proj-1/global/networks/default"},
	}); err != nil {
		t.Fatalf("SaveFirewallRules() error = %v", err)
	}
	if err := cache.SaveRoutes(project, []providers.Route{
		{ProjectID: project, Name: "default-route", Network: "projects/proj-1/global/networks/default"},
	}); err != nil {
		t.Fatalf("SaveRoutes() error = %v", err)
	}
	if err := cache.SaveServiceAccounts(project, []providers.ServiceAccount{
		{ProjectID: project, Email: "runner@proj-1.iam.gserviceaccount.com"},
	}); err != nil {
		t.Fatalf("SaveServiceAccounts() error = %v", err)
	}
	if err := cache.SaveIAMBindings(project, []providers.IAMBinding{
		{ProjectID: project, Member: "serviceAccount:runner@proj-1.iam.gserviceaccount.com", Role: "roles/run.developer"},
	}); err != nil {
		t.Fatalf("SaveIAMBindings() error = %v", err)
	}
	return cache
}

func TestRelationsVM(t *testing.T) {
	cache := seedCache(t)
	res, err := Relations(cache, providers.RelationsRequest{
		Focus: providers.ResourceRef{Kind: providers.KindVM, Project: "proj-1", Zone: "europe-west1-b", Name: "web-1"},
	})
	if err != nil {
		t.Fatalf("Relations() error = %v", err)
	}
	want := []providers.Relation{
		{To: providers.ResourceRef{Kind: providers.KindSubnet, Project: "proj-1", Region: "europe-west1", Name: "main"}, Label: "nic0"},
		{To: providers.ResourceRef{Kind: providers.KindDisk, Project: "proj-1", Zone: "europe-west1-b", Name: "web-1-boot"}, Label: "boot disk"},
		{To: providers.ResourceRef{Kind: providers.KindDisk, Project: "proj-1", Zone: "europe-west1-b", Name: "data-1"}, Label: "disk"},
		{To: providers.ResourceRef{Kind: providers.KindDisk, Project: "proj-1", Zone: "europe-west1-b", Name: "data-2"}, Label: "disk"},
		{To: providers.ResourceRef{Kind: providers.KindSA, Project: "proj-1", Name: "runner@proj-1.iam.gserviceaccount.com"}, Label: "service account"},
	}
	if len(res.Edges) != len(want) {
		t.Fatalf("got %d edges, want %d: %+v", len(res.Edges), len(want), res.Edges)
	}
	for i, w := range want {
		if res.Edges[i].To != w.To || res.Edges[i].Label != w.Label {
			t.Errorf("edge %d = %+v, want to=%+v label=%q", i, res.Edges[i], w.To, w.Label)
		}
	}
}

func TestRelationsDisk(t *testing.T) {
	cache := seedCache(t)
	res, err := Relations(cache, providers.RelationsRequest{
		Focus: providers.ResourceRef{Kind: providers.KindDisk, Project: "proj-1", Zone: "europe-west1-b", Name: "data-1"},
	})
	if err != nil {
		t.Fatalf("Relations() error = %v", err)
	}
	want := []providers.Relation{
		{From: providers.ResourceRef{Kind: providers.KindDisk, Project: "proj-1", Zone: "europe-west1-b", Name: "data-1"},
			To: providers.ResourceRef{Kind: providers.KindVM, Project: "proj-1", Zone: "europe-west1-b", Name: "web-1"}, Label: "attached to"},
	}
	if !reflect.DeepEqual(res.Edges, want) {
		t.Fatalf("edges = %+v, want %+v", res.Edges, want)
	}
}

func TestRelationsDiskSourceImage(t *testing.T) {
	cache := seedCache(t)
	res, err := Relations(cache, providers.RelationsRequest{
		Focus: providers.ResourceRef{Kind: providers.KindDisk, Project: "proj-1", Zone: "europe-west1-b", Name: "data-2"},
	})
	if err != nil {
		t.Fatalf("Relations() error = %v", err)
	}
	want := []providers.Relation{
		{From: providers.ResourceRef{Kind: providers.KindDisk, Project: "proj-1", Zone: "europe-west1-b", Name: "data-2"},
			To: providers.ResourceRef{Kind: "image", Project: "proj-1", Name: "debian-12"}, Label: "source image"},
	}
	if !reflect.DeepEqual(res.Edges, want) {
		t.Fatalf("edges = %+v, want %+v", res.Edges, want)
	}
}

func TestRelationsNetwork(t *testing.T) {
	cache := seedCache(t)
	res, err := Relations(cache, providers.RelationsRequest{
		Focus: providers.ResourceRef{Kind: providers.KindNetwork, Project: "proj-1", Name: "default"},
	})
	if err != nil {
		t.Fatalf("Relations() error = %v", err)
	}
	labels := map[string]bool{}
	for _, e := range res.Edges {
		labels[e.Label] = true
	}
	for _, want := range []string{"subnet", "firewall", "route"} {
		if !labels[want] {
			t.Errorf("no %q edge, got %+v", want, res.Edges)
		}
	}
	if len(res.Edges) != 3 {
		t.Fatalf("got %d edges, want 3: %+v", len(res.Edges), res.Edges)
	}
}

func TestRelationsSA(t *testing.T) {
	cache := seedCache(t)
	res, err := Relations(cache, providers.RelationsRequest{
		Focus: providers.ResourceRef{Kind: providers.KindSA, Project: "proj-1", Name: "runner@proj-1.iam.gserviceaccount.com"},
	})
	if err != nil {
		t.Fatalf("Relations() error = %v", err)
	}
	vmSeen, roleSeen := false, false
	for _, e := range res.Edges {
		if e.To.Kind == providers.KindVM && e.To.Name == "web-1" {
			vmSeen = true
		}
		if e.To.Kind == "iam binding" && e.Label == "member of roles/run.developer" {
			roleSeen = true
		}
	}
	if !vmSeen || !roleSeen {
		t.Fatalf("vmSeen=%v roleSeen=%v, edges %+v", vmSeen, roleSeen, res.Edges)
	}
}

func TestRelationsUnknownKind(t *testing.T) {
	cache := seedCache(t)
	res, err := Relations(cache, providers.RelationsRequest{
		Focus: providers.ResourceRef{Kind: "mystery", Project: "proj-1", Name: "x"},
	})
	if err != nil {
		t.Fatalf("Relations() error = %v", err)
	}
	if len(res.Edges) != 0 {
		t.Fatalf("unknown kind produced edges: %+v", res.Edges)
	}
}

func TestRelationsNodeBudget(t *testing.T) {
	cache := seedCache(t)
	res, err := Relations(cache, providers.RelationsRequest{
		Focus:      providers.ResourceRef{Kind: providers.KindVM, Project: "proj-1", Zone: "europe-west1-b", Name: "web-1"},
		NodeBudget: 2, // focus + one edge target, everything else drops
	})
	if err != nil {
		t.Fatalf("Relations() error = %v", err)
	}
	if len(res.Edges) != 1 {
		t.Fatalf("budget 2 produced %d edges, want 1: %+v", len(res.Edges), res.Edges)
	}
}

func TestRelationsMissingKinds(t *testing.T) {
	// Fresh cache: nothing fetched, so the resolver reports the kinds
	// it would have consulted as missing.
	cache, err := providers.NewCacheAt(filepath.Join(t.TempDir(), "empty.db"))
	if err != nil {
		t.Fatalf("NewCacheAt() error = %v", err)
	}
	t.Cleanup(func() { cache.Close() })

	res, err := Relations(cache, providers.RelationsRequest{
		Focus: providers.ResourceRef{Kind: providers.KindVM, Project: "proj-1", Zone: "europe-west1-b", Name: "web-1"},
	})
	if err != nil {
		t.Fatalf("Relations() error = %v", err)
	}
	// VM is recorded as consulted even though the lookup found nothing.
	// The list is the full GCP kind vocabulary minus the focus kind.
	want := []string{"disk", "network", "subnet", "sa",
		"firewall", "route", "peering", "vpn", "ip", "lb", "ig", "template",
		"cluster", "nodepool", "workload", "dnszone", "dnsrecord",
		"snapshot", "image", "bucket", "reservation"}
	if !reflect.DeepEqual(res.MissingKinds, want) {
		t.Fatalf("MissingKinds = %v, want %v", res.MissingKinds, want)
	}
}

func TestNetworkNameFromURL(t *testing.T) {
	cases := map[string]string{
		"projects/p/global/networks/default":               "default",
		"projects/p/regions/europe-west1/subnetworks/main": "main",
		"":     "",
		"bare": "bare",
	}
	for in, want := range cases {
		if got := networkNameFromURL(in); got != want {
			t.Errorf("networkNameFromURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRegionFromName(t *testing.T) {
	cases := map[string]string{
		"europe-west1-b": "europe-west1",
		"projects/p/regions/europe-west1/subnetworks/main": "europe-west1",
		"": "",
	}
	for in, want := range cases {
		if got := regionFromName(in); got != want {
			t.Errorf("regionFromName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestVMRefFromURL(t *testing.T) {
	ref := vmRefFromURL("proj-1", "projects/proj-1/zones/europe-west1-b/instances/web-1")
	want := providers.ResourceRef{Kind: providers.KindVM, Project: "proj-1", Zone: "europe-west1-b", Name: "web-1"}
	if ref != want {
		t.Fatalf("vmRefFromURL() = %+v, want %+v", ref, want)
	}
}

// seedGraphCache extends the seedCache world with one row per remaining
// kind, wired to the same network and project so each new focus kind
// has a cached counterpart to point at.
func seedGraphCache(t *testing.T) *providers.Cache {
	cache := seedCache(t)
	t.Helper()
	const project = "proj-1"
	if err := cache.SaveIPAddresses(project, []providers.IPAddress{
		{ProjectID: project, Name: "lb-ip", Address: "34.10.10.10", Region: "europe-west1", Network: "projects/proj-1/global/networks/default"},
	}); err != nil {
		t.Fatalf("SaveIPAddresses() error = %v", err)
	}
	if err := cache.SaveForwardingRules(project, []providers.ForwardingRule{
		{ProjectID: project, Name: "web-lb", Region: "europe-west1", IPAddress: "34.10.10.10", TargetKind: "backendServices", Target: "web-backend"},
	}); err != nil {
		t.Fatalf("SaveForwardingRules() error = %v", err)
	}
	if err := cache.SaveBackendServices(project, []providers.BackendService{
		{ProjectID: project, Name: "web-backend", Region: "europe-west1", Backends: []providers.Backend{{Group: "projects/proj-1/zones/europe-west1-b/instanceGroups/web-ig"}}},
	}); err != nil {
		t.Fatalf("SaveBackendServices() error = %v", err)
	}
	if err := cache.SaveInstanceGroups(project, []providers.InstanceGroup{
		{ProjectID: project, Name: "web-ig", Zone: "europe-west1-b", Network: "projects/proj-1/global/networks/default",
			Subnetwork: "projects/proj-1/regions/europe-west1/subnetworks/main", Template: "projects/proj-1/regions/europe-west1/instanceTemplates/web-tpl"},
	}); err != nil {
		t.Fatalf("SaveInstanceGroups() error = %v", err)
	}
	if err := cache.SaveInstanceTemplates(project, []providers.InstanceTemplate{
		{ProjectID: project, Name: "web-tpl", Location: "europe-west1", Disks: []providers.InstanceTemplateDisk{{Boot: true, SourceImage: "projects/proj-1/global/images/debian-12"}}},
	}); err != nil {
		t.Fatalf("SaveInstanceTemplates() error = %v", err)
	}
	if err := cache.SaveClusters(project, []providers.Cluster{
		{ProjectID: project, Name: "gke-main", Location: "europe-west1", NodePools: []providers.ClusterNodePool{{Name: "pool-1", NodeCount: 2}}},
	}); err != nil {
		t.Fatalf("SaveClusters() error = %v", err)
	}
	if err := cache.SaveClusterNodes(project, "gke-main", []providers.ClusterNode{
		{ProjectID: project, Cluster: "gke-main", Name: "gke-gke-main-pool-1-abc", NodePool: "pool-1"},
	}); err != nil {
		t.Fatalf("SaveClusterNodes() error = %v", err)
	}
	if err := cache.SaveWorkloads(project, "gke-main", []providers.Workload{
		{ProjectID: project, Cluster: "gke-main", Kind: "Deployment", Namespace: "default", Name: "api", Pods: []string{"api-1", "api-2"}},
	}); err != nil {
		t.Fatalf("SaveWorkloads() error = %v", err)
	}
	// SaveVMs replaces the project's rows, so re-seed the VM world
	// together with the GKE node.
	if err := cache.SaveVMs(project, []providers.VM{
		{ProjectID: project, Name: "web-1", Zone: "europe-west1-b",
			Interfaces: []providers.VMInterface{{
				Network:    "projects/proj-1/global/networks/default",
				Subnetwork: "projects/proj-1/regions/europe-west1/subnetworks/main",
			}},
			BootDisk:        &providers.VMDisk{Name: "web-1-boot"},
			DataDisks:       []providers.VMDisk{{Name: "data-1"}, {Name: "data-2"}},
			ServiceAccounts: []providers.VMServiceAccount{{Email: "runner@proj-1.iam.gserviceaccount.com"}}},
		{ProjectID: project, Name: "gke-gke-main-pool-1-abc", Zone: "europe-west1-b"},
	}); err != nil {
		t.Fatalf("SaveVMs() error = %v", err)
	}
	if err := cache.SaveDNSZones(project, []providers.DNSZone{
		{ProjectID: project, Name: "zone-1", DNSName: "example.com."},
	}); err != nil {
		t.Fatalf("SaveDNSZones() error = %v", err)
	}
	if err := cache.SaveDNSRecords(project, "zone-1", []providers.DNSRecord{
		{ProjectID: project, Zone: "zone-1", Name: "www.example.com.", Type: "A", Data: []string{"34.10.10.10"}},
	}); err != nil {
		t.Fatalf("SaveDNSRecords() error = %v", err)
	}
	if err := cache.SaveSnapshots(project, []providers.Snapshot{
		{ProjectID: project, Name: "snap-1", SourceDisk: "projects/proj-1/zones/europe-west1-b/disks/web-1-boot"},
	}); err != nil {
		t.Fatalf("SaveSnapshots() error = %v", err)
	}
	if err := cache.SaveImages(project, []providers.Image{
		{ProjectID: project, Name: "img-1", Source: "projects/proj-1/global/snapshots/snap-1"},
	}); err != nil {
		t.Fatalf("SaveImages() error = %v", err)
	}
	if err := cache.SaveNetworkPeerings(project, []providers.NetworkPeering{
		{ProjectID: project, Network: "projects/proj-1/global/networks/default", Name: "peer-1", PeerNetwork: "projects/proj-1/global/networks/other", PeerProject: project},
	}); err != nil {
		t.Fatalf("SaveNetworkPeerings() error = %v", err)
	}
	if err := cache.SaveBuckets(project, []providers.Bucket{
		{ProjectID: project, Name: "assets"},
	}); err != nil {
		t.Fatalf("SaveBuckets() error = %v", err)
	}
	if err := cache.SaveBucketIAMBindings(project, "assets", []providers.BucketIAMBinding{
		{ProjectID: project, Bucket: "assets", Member: "serviceAccount:runner@proj-1.iam.gserviceaccount.com", Role: "roles/storage.objectViewer"},
	}); err != nil {
		t.Fatalf("SaveBucketIAMBindings() error = %v", err)
	}
	if err := cache.SaveReservations(project, []providers.Reservation{
		{ProjectID: project, Name: "res-1", Zone: "europe-west1-b", Commitment: "projects/proj-1/zones/europe-west1-b/commitments/commit-1"},
	}); err != nil {
		t.Fatalf("SaveReservations() error = %v", err)
	}
	if err := cache.SaveVPNGateways(project, []providers.VPNGateway{
		{ProjectID: project, Name: "vpn-1", Region: "europe-west1", Network: "projects/proj-1/global/networks/default", Tunnels: []providers.VPNTunnel{{Name: "tunnel-1", Status: "UP"}}},
	}); err != nil {
		t.Fatalf("SaveVPNGateways() error = %v", err)
	}
	return cache
}

// edgesFrom collects the edges of the focused kind for assertions that
// only care about targets and labels.
type edgeKey struct {
	kind  string
	name  string
	label string
}

func edgesOf(t *testing.T, cache *providers.Cache, focus providers.ResourceRef) map[edgeKey]bool {
	t.Helper()
	res, err := Relations(cache, providers.RelationsRequest{Focus: focus})
	if err != nil {
		t.Fatalf("Relations() error = %v", err)
	}
	got := map[edgeKey]bool{}
	for _, e := range res.Edges {
		got[edgeKey{e.To.Kind, e.To.Name, e.Label}] = true
	}
	return got
}

func TestRelationsSubnet(t *testing.T) {
	got := edgesOf(t, seedCache(t), providers.ResourceRef{Kind: providers.KindSubnet, Project: "proj-1", Region: "europe-west1", Name: "main"})
	for _, want := range []edgeKey{
		{providers.KindNetwork, "default", "network"},
		{providers.KindVM, "web-1", "nic"},
	} {
		if !got[want] {
			t.Errorf("missing edge %+v, got %+v", want, got)
		}
	}
}

func TestRelationsFirewall(t *testing.T) {
	cache := seedCache(t)
	if err := cache.SaveFirewallRules("proj-1", []providers.FirewallRule{
		{ProjectID: "proj-1", Name: "allow-ssh", Network: "projects/proj-1/global/networks/default", Targets: "serviceAccount:runner@proj-1.iam.gserviceaccount.com"},
	}); err != nil {
		t.Fatalf("SaveFirewallRules() error = %v", err)
	}
	got := edgesOf(t, cache, providers.ResourceRef{Kind: providers.KindFirewall, Project: "proj-1", Name: "allow-ssh"})
	for _, want := range []edgeKey{
		{providers.KindNetwork, "default", "network"},
		{providers.KindSA, "runner@proj-1.iam.gserviceaccount.com", "target sa"},
	} {
		if !got[want] {
			t.Errorf("missing edge %+v, got %+v", want, got)
		}
	}
}

func TestRelationsIP(t *testing.T) {
	got := edgesOf(t, seedGraphCache(t), providers.ResourceRef{Kind: providers.KindIP, Project: "proj-1", Region: "europe-west1", Name: "lb-ip"})
	for _, want := range []edgeKey{
		{providers.KindLB, "web-lb", "forwarding rule"},
	} {
		if !got[want] {
			t.Errorf("missing edge %+v, got %+v", want, got)
		}
	}
}

func TestRelationsLB(t *testing.T) {
	got := edgesOf(t, seedGraphCache(t), providers.ResourceRef{Kind: providers.KindLB, Project: "proj-1", Region: "europe-west1", Name: "web-lb"})
	for _, want := range []edgeKey{
		{"backend service", "web-backend", "backend service"},
		{providers.KindIG, "web-ig", "backend group"},
	} {
		if !got[want] {
			t.Errorf("missing edge %+v, got %+v", want, got)
		}
	}
}

func TestRelationsIG(t *testing.T) {
	got := edgesOf(t, seedGraphCache(t), providers.ResourceRef{Kind: providers.KindIG, Project: "proj-1", Zone: "europe-west1-b", Name: "web-ig"})
	for _, want := range []edgeKey{
		{providers.KindTemplate, "web-tpl", "template"},
		{providers.KindSubnet, "main", "subnet"},
		{"backend service", "web-backend", "backend of"},
	} {
		if !got[want] {
			t.Errorf("missing edge %+v, got %+v", want, got)
		}
	}
}

func TestRelationsTemplate(t *testing.T) {
	got := edgesOf(t, seedGraphCache(t), providers.ResourceRef{Kind: providers.KindTemplate, Project: "proj-1", Name: "web-tpl"})
	for _, want := range []edgeKey{
		{providers.KindImage, "debian-12", "source image"},
		{providers.KindIG, "web-ig", "instance group"},
	} {
		if !got[want] {
			t.Errorf("missing edge %+v, got %+v", want, got)
		}
	}
}

func TestRelationsCluster(t *testing.T) {
	got := edgesOf(t, seedGraphCache(t), providers.ResourceRef{Kind: providers.KindCluster, Project: "proj-1", Name: "gke-main"})
	for _, want := range []edgeKey{
		{providers.KindNodePool, "pool-1", "node pool"},
		{providers.KindVM, "gke-gke-main-pool-1-abc", "node"},
		{providers.KindWorkload, "default/api", "workload"},
	} {
		if !got[want] {
			t.Errorf("missing edge %+v, got %+v", want, got)
		}
	}
}

func TestRelationsNodePool(t *testing.T) {
	got := edgesOf(t, seedGraphCache(t), providers.ResourceRef{Kind: providers.KindNodePool, Project: "proj-1", Name: "pool-1"})
	for _, want := range []edgeKey{
		{providers.KindCluster, "gke-main", "cluster"},
		{providers.KindVM, "gke-gke-main-pool-1-abc", "node"},
	} {
		if !got[want] {
			t.Errorf("missing edge %+v, got %+v", want, got)
		}
	}
}

func TestRelationsWorkload(t *testing.T) {
	got := edgesOf(t, seedGraphCache(t), providers.ResourceRef{Kind: providers.KindWorkload, Project: "proj-1", Name: "default/api"})
	for _, want := range []edgeKey{
		{providers.KindCluster, "gke-main", "cluster"},
		{providers.KindPod, "api-1", "pod"},
		{providers.KindPod, "api-2", "pod"},
	} {
		if !got[want] {
			t.Errorf("missing edge %+v, got %+v", want, got)
		}
	}
}

func TestRelationsDNSZone(t *testing.T) {
	got := edgesOf(t, seedGraphCache(t), providers.ResourceRef{Kind: providers.KindDNSZone, Project: "proj-1", Name: "zone-1"})
	if !got[edgeKey{providers.KindDNSRecord, "www.example.com.", "record A"}] {
		t.Errorf("missing record edge, got %+v", got)
	}
}

func TestRelationsDNSRecord(t *testing.T) {
	got := edgesOf(t, seedGraphCache(t), providers.ResourceRef{Kind: providers.KindDNSRecord, Project: "proj-1", Name: "www.example.com."})
	for _, want := range []edgeKey{
		{providers.KindDNSZone, "zone-1", "zone"},
		{providers.KindIP, "lb-ip", "resolves to"},
	} {
		if !got[want] {
			t.Errorf("missing edge %+v, got %+v", want, got)
		}
	}
}

func TestRelationsSnapshot(t *testing.T) {
	got := edgesOf(t, seedGraphCache(t), providers.ResourceRef{Kind: providers.KindSnapshot, Project: "proj-1", Name: "snap-1"})
	if !got[edgeKey{providers.KindDisk, "web-1-boot", "source disk"}] {
		t.Errorf("missing source disk edge, got %+v", got)
	}
}

func TestRelationsImage(t *testing.T) {
	got := edgesOf(t, seedGraphCache(t), providers.ResourceRef{Kind: providers.KindImage, Project: "proj-1", Name: "img-1"})
	if !got[edgeKey{providers.KindSnapshot, "snap-1", "source snapshot"}] {
		t.Errorf("missing source snapshot edge, got %+v", got)
	}
}

func TestRelationsPeering(t *testing.T) {
	got := edgesOf(t, seedGraphCache(t), providers.ResourceRef{Kind: providers.KindPeering, Project: "proj-1", Name: "peer-1"})
	for _, want := range []edgeKey{
		{providers.KindNetwork, "default", "network"},
		{providers.KindNetwork, "other", "peer network"},
	} {
		if !got[want] {
			t.Errorf("missing edge %+v, got %+v", want, got)
		}
	}
}

func TestRelationsRouteHop(t *testing.T) {
	cache := seedCache(t)
	if err := cache.SaveRoutes("proj-1", []providers.Route{
		{ProjectID: "proj-1", Name: "hop-route", Network: "projects/proj-1/global/networks/default", NextHopKind: "", NextHop: "10.0.0.2"},
	}); err != nil {
		t.Fatalf("SaveRoutes() error = %v", err)
	}
	if err := cache.SaveVMs("proj-1", []providers.VM{{
		ProjectID: "proj-1", Name: "nat-vm", Zone: "europe-west1-b",
		Interfaces: []providers.VMInterface{{InternalIP: "10.0.0.2", Network: "projects/proj-1/global/networks/default"}},
	}}); err != nil {
		t.Fatalf("SaveVMs() error = %v", err)
	}
	got := edgesOf(t, cache, providers.ResourceRef{Kind: providers.KindRoute, Project: "proj-1", Name: "hop-route"})
	for _, want := range []edgeKey{
		{providers.KindNetwork, "default", "network"},
		{providers.KindVM, "nat-vm", "next hop"},
	} {
		if !got[want] {
			t.Errorf("missing edge %+v, got %+v", want, got)
		}
	}
}

func TestRelationsBucket(t *testing.T) {
	got := edgesOf(t, seedGraphCache(t), providers.ResourceRef{Kind: providers.KindBucket, Project: "proj-1", Name: "assets"})
	if !got[edgeKey{providers.KindSA, "runner@proj-1.iam.gserviceaccount.com", "grant roles/storage.objectViewer"}] {
		t.Errorf("missing grant edge, got %+v", got)
	}
}

func TestRelationsReservation(t *testing.T) {
	got := edgesOf(t, seedGraphCache(t), providers.ResourceRef{Kind: providers.KindReservation, Project: "proj-1", Zone: "europe-west1-b", Name: "res-1"})
	if !got[edgeKey{"commitment", "commit-1", "commitment"}] {
		t.Errorf("missing commitment edge, got %+v", got)
	}
}

func TestRelationsVPN(t *testing.T) {
	got := edgesOf(t, seedGraphCache(t), providers.ResourceRef{Kind: providers.KindVPN, Project: "proj-1", Region: "europe-west1", Name: "vpn-1"})
	for _, want := range []edgeKey{
		{providers.KindNetwork, "default", "network"},
		{"vpn tunnel", "tunnel-1", "tunnel"},
	} {
		if !got[want] {
			t.Errorf("missing edge %+v, got %+v", want, got)
		}
	}
}

func TestRelationsDepth2Walk(t *testing.T) {
	cache := seedCache(t)
	// web-1 -> data-2 (disk) -> debian-12 (source image) proves two
	// hops: the disk's payload names the image only the second
	// resolver round can reach.
	res, err := Relations(cache, providers.RelationsRequest{
		Focus: providers.ResourceRef{Kind: providers.KindVM, Project: "proj-1", Zone: "europe-west1-b", Name: "web-1"},
		Depth: 2,
	})
	if err != nil {
		t.Fatalf("Relations() error = %v", err)
	}
	imageSeen := false
	for _, e := range res.Edges {
		if e.To.Kind == "image" && e.To.Name == "debian-12" && e.Label == "source image" {
			imageSeen = true
		}
	}
	if !imageSeen {
		t.Fatalf("depth 2 did not reach the disk source image: %+v", res.Edges)
	}
}

func TestRelationsDepth1StopsAtNeighbors(t *testing.T) {
	cache := seedCache(t)
	res, err := Relations(cache, providers.RelationsRequest{
		Focus: providers.ResourceRef{Kind: providers.KindVM, Project: "proj-1", Zone: "europe-west1-b", Name: "web-1"},
		Depth: 1,
	})
	if err != nil {
		t.Fatalf("Relations() error = %v", err)
	}
	for _, e := range res.Edges {
		if e.To.Kind == "image" {
			t.Fatalf("depth 1 walked past the neighbors: %+v", res.Edges)
		}
	}
}

func TestRelationsTruncatedFlag(t *testing.T) {
	cache := seedCache(t)
	// Budget 2 = focus + one new edge target; the walk drops the rest
	// and the truncation flag says so. The subnet back-edge to the
	// focus still appears because both nodes are already in budget.
	res, err := Relations(cache, providers.RelationsRequest{
		Focus: providers.ResourceRef{Kind: providers.KindVM, Project: "proj-1", Zone: "europe-west1-b", Name: "web-1"},
		Depth: 4, NodeBudget: 2,
	})
	if err != nil {
		t.Fatalf("Relations() error = %v", err)
	}
	if len(res.Edges) != 2 {
		t.Fatalf("budget 2 produced %d edges, want 2: %+v", len(res.Edges), res.Edges)
	}
	if !res.Truncated {
		t.Fatal("Truncated = false, want true")
	}
}
