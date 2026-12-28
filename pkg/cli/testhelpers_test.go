package cli

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/elferherrera/lazycloud/pkg/providers"
)

// testDeps builds deps with a real temp cache, injected fetchers, no
// LAZYCLOUD_PROJECT, and a no-op view-update recorder.
func testDeps(t *testing.T, fetchers Fetchers) (deps, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	cachePath := filepath.Join(t.TempDir(), "cache.db")
	openCache := func() (*providers.Cache, error) { return providers.NewCacheAt(cachePath) }
	return deps{
		openCache:  openCache,
		fetchers:   fetchers,
		envProject: func() string { return "" },
		saveViewUpdate: func(_ *providers.Cache, _, _ string) error {
			return nil
		},
	}, new(bytes.Buffer), new(bytes.Buffer)
}

// fixedFetchers returns fetchers yielding one canned object per
// resource, so refresh writes known data for every noun.
func fixedFetchers() Fetchers {
	return Fetchers{
		Projects: func() ([]providers.Project, error) {
			return []providers.Project{{ProjectID: "p1", Name: "one", ProjectNumber: "1"}}, nil
		},
		VMs: func(string) ([]providers.VM, error) {
			return []providers.VM{{ProjectID: "p1", Name: "vm-01", Zone: "europe-west1-b", MachineType: "e2-small", Status: "RUNNING", Interfaces: []providers.VMInterface{{InternalIP: "10.0.0.5"}}, UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		Disks: func(string) ([]providers.Disk, error) {
			return []providers.Disk{{ProjectID: "p1", Name: "disk-01", Zone: "europe-west1-b", SizeGB: 10, Type: "pd-ssd", Status: "READY", Users: []string{"vm-01"}, UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		Clusters: func(string) ([]providers.Cluster, error) {
			return []providers.Cluster{{ProjectID: "p1", Name: "cluster-01", Location: "europe-west1", Status: "RUNNING", Version: "1.31", NodePools: []providers.ClusterNodePool{{Name: "pool-1", Version: "1.31", NodeCount: 1}, {Name: "pool-2", Version: "1.31", NodeCount: 2}}, CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		Networks: func(string) ([]providers.Network, error) {
			return []providers.Network{{ProjectID: "p1", Name: "net-01", RoutingMode: "GLOBAL", UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		Subnetworks: func(string) ([]providers.Subnetwork, error) {
			return []providers.Subnetwork{{ProjectID: "p1", Name: "subnet-01", Region: "europe-west1", Network: "net-01", IPRange: "10.0.0.0/24", Status: "READY", UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		Buckets: func(string) ([]providers.Bucket, error) {
			return []providers.Bucket{{ProjectID: "p1", Name: "bucket-01", Location: "EU", StorageClass: "STANDARD", Versioning: true, CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		ServiceAccounts: func(string) ([]providers.ServiceAccount, error) {
			return []providers.ServiceAccount{{ProjectID: "p1", Email: "sa-01@p1.iam.gserviceaccount.com", DisplayName: "sa one", UniqueID: "123", UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		IAMBindings: func(string) ([]providers.IAMBinding, error) {
			return []providers.IAMBinding{{ProjectID: "p1", Member: "user:x@example.com", Role: "roles/viewer", UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		IPAddresses: func(string) ([]providers.IPAddress, error) {
			return []providers.IPAddress{{ProjectID: "p1", Name: "ip-01", Address: "34.10.1.1", AddressType: "EXTERNAL", Status: "RESERVED", Region: "europe-west1", Network: "net-01", Subnetwork: "subnet-01", UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		Peerings: func(string) ([]providers.NetworkPeering, error) {
			return []providers.NetworkPeering{{ProjectID: "p1", Network: "net-01", Name: "peer-to-prod", PeerNetwork: "net-prod", PeerProject: "prod", State: "ACTIVE", ExchangeSubnetRoutes: true, UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		Routes: func(string) ([]providers.Route, error) {
			return []providers.Route{{ProjectID: "p1", Name: "route-01", Network: "net-01", DestRange: "10.0.0.0/24", Priority: 100, NextHopKind: "ip", NextHop: "10.0.0.1", UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		Firewalls: func(string) ([]providers.FirewallRule, error) {
			return []providers.FirewallRule{{ProjectID: "p1", Name: "fw-01", Network: "net-01", Direction: "INGRESS", Priority: 1000, Action: "allow tcp:443", Source: "0.0.0.0/0", Targets: "tag-https", UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		ForwardingRules: func(string) ([]providers.ForwardingRule, error) {
			return []providers.ForwardingRule{
				{ProjectID: "p1", Name: "lb-01", Region: "europe-west1", IPAddress: "34.10.2.2", PortRange: "443", Protocol: "HTTPS", Scheme: "EXTERNAL_MANAGED", TargetKind: "targetHttpsProxy", Target: "proxy-01", TargetURL: "projects/p1/global/targetHttpsProxies/proxy-01", UpdatedAt: "2026-01-02T10:00:00Z"},
				{ProjectID: "p1", Name: "psc-endpoint-01", Region: "europe-west1", IPAddress: "10.5.0.7", Protocol: "TCP", Scheme: "INTERNAL_MANAGED", TargetKind: "serviceAttachments", Target: "sa-01", TargetURL: "projects/p1/regions/europe-west1/serviceAttachments/sa-01", UpdatedAt: "2026-01-02T10:00:00Z"},
			}, nil
		},
		TargetProxies: func(string) ([]providers.TargetProxy, error) {
			return []providers.TargetProxy{{ProjectID: "p1", Kind: "https", Name: "proxy-01", URLMap: "map-01", UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		URLMaps: func(string) ([]providers.URLMap, error) {
			return []providers.URLMap{{ProjectID: "p1", Name: "map-01", DefaultService: "svc-01", UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		BackendServices: func(string) ([]providers.BackendService, error) {
			return []providers.BackendService{{ProjectID: "p1", Name: "svc-01", Region: "europe-west1", Protocol: "HTTPS", Backends: []providers.Backend{{Group: "ig-01"}}, UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		DNSZones: func(string) ([]providers.DNSZone, error) {
			return []providers.DNSZone{{ProjectID: "p1", Name: "zone-01", DNSName: "example.com.", Visibility: "public", UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		CloudRouters: func(string) ([]providers.CloudRouter, error) {
			return []providers.CloudRouter{{ProjectID: "p1", Name: "router-01", Region: "europe-west1", Network: "net-01", BGPASN: 65001, Peers: []providers.CloudRouterPeer{{Name: "peer-01"}}, NATs: []string{"nat-01"}, UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		ServiceAttachments: func(string) ([]providers.ServiceAttachment, error) {
			return []providers.ServiceAttachment{{ProjectID: "p1", Name: "sa-01", Region: "europe-west1", TargetService: "svc.example.com", Description: "producer service", Connections: []providers.PSCConnection{{Endpoint: "projects/p2/regions/europe-west1/endpoints/e1", Project: "p2", Status: "ACCEPTED"}}, UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		VPNGateways: func(string) ([]providers.VPNGateway, error) {
			return []providers.VPNGateway{{ProjectID: "p1", Name: "vpn-01", Type: "ha", Region: "europe-west1", Network: "net-01", IPs: []string{"34.10.3.3"}, Tunnels: []providers.VPNTunnel{{Name: "tunnel-01", Status: "UP"}}, UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		InstanceGroups: func(string) ([]providers.InstanceGroup, error) {
			return []providers.InstanceGroup{{ProjectID: "p1", Name: "ig-01", Zone: "europe-west1-b", Type: "managed", Size: 2, Network: "net-01", Subnetwork: "subnet-01", UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		Reservations: func(string) ([]providers.Reservation, error) {
			return []providers.Reservation{{ProjectID: "p1", Name: "res-01", Zone: "europe-west1-b", MachineType: "e2-small", Count: 3, InUseCount: 1, Status: "READY", UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		Images: func(projectID string) ([]providers.Image, error) {
			return []providers.Image{{ProjectID: projectID, Name: "img-01", Family: "app-base", Status: "READY", SizeGB: 20, Source: "disk-01", CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		InstanceTemplates: func(string) ([]providers.InstanceTemplate, error) {
			return []providers.InstanceTemplate{{
				ProjectID: "p1", Name: "tpl-01", Location: "global", MachineType: "e2-small",
				Disks:      []providers.InstanceTemplateDisk{{DeviceName: "boot", SourceImage: "img-01", DiskSizeGB: 20, DiskType: "pd-ssd", Boot: true}},
				Interfaces: []providers.InstanceTemplateInterface{{Network: "net-01", Subnetwork: "subnet-01"}},
				UpdatedAt:  "2026-01-02T10:00:00Z",
			}}, nil
		},
		Snapshots: func(string) ([]providers.Snapshot, error) {
			return []providers.Snapshot{{ProjectID: "p1", Name: "snap-01", SourceDisk: "disk-01", SizeGB: 10, Status: "READY", CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		CustomRoles: func(string) ([]providers.CustomRole, error) {
			return []providers.CustomRole{{ProjectID: "p1", Name: "role-01", Title: "Role 01", Stage: "GA", Permissions: []string{"compute.instances.get"}, UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		ClusterWorkloads: func(projectID, location, cluster string) ([]providers.Workload, error) {
			return []providers.Workload{{ProjectID: projectID, Cluster: cluster, Kind: "deployment", Namespace: "default", Name: "web", Replicas: "2/2", Images: []string{"nginx:1.27"}, UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		ClusterNodes: func(projectID, location, cluster string) ([]providers.ClusterNode, error) {
			return []providers.ClusterNode{{ProjectID: projectID, Cluster: cluster, Name: "node-01", NodePool: "pool-1", Status: "READY", InternalIP: "10.6.0.1", UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		ZoneDNSRecords: func(projectID, zone string) ([]providers.DNSRecord, error) {
			return []providers.DNSRecord{{ProjectID: projectID, Zone: zone, Name: "app.example.com.", Type: "A", TTL: 300, Data: []string{"34.10.4.4"}, UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
		BucketIAMBindings: func(projectID, bucket string) ([]providers.BucketIAMBinding, error) {
			return []providers.BucketIAMBinding{{ProjectID: projectID, Bucket: bucket, Member: "user:x@example.com", Role: "roles/storage.objectViewer", UpdatedAt: "2026-01-02T10:00:00Z"}}, nil
		},
	}
}
