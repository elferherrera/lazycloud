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
			To:   providers.ResourceRef{Kind: providers.KindVM, Project: "proj-1", Zone: "europe-west1-b", Name: "web-1"}, Label: "attached to"},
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
	want := []string{"disk", "network", "subnet", "sa"}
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
