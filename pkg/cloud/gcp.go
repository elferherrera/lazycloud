package cloud

import (
	"github.com/elferherrera/lazycloud/pkg/providers"
	"github.com/elferherrera/lazycloud/pkg/providers/gcp"
)

// GCP registration mirrors nebius.go: one cloud, one registration
// file, no edits anywhere else to add or change it. GCP fills every
// optional fetcher too, so the full noun set is registered for it.
func gcpFetchers() Fetchers {
	return Fetchers{
		Projects:        gcp.ListGcloudProjects,
		VMs:             gcp.ListProjectVMs,
		Disks:           gcp.ListProjectDisks,
		Clusters:        gcp.ListProjectClusters,
		Networks:        gcp.ListProjectNetworks,
		Subnetworks:     gcp.ListProjectSubnetworks,
		Buckets:         gcp.ListProjectBuckets,
		ServiceAccounts: gcp.ListProjectServiceAccounts,
		IAMBindings:     gcp.ListProjectIAMPolicy,

		IPAddresses:        gcp.ListProjectIPAddresses,
		Peerings:           gcp.ListProjectPeerings,
		Routes:             gcp.ListProjectRoutes,
		Firewalls:          gcp.ListProjectFirewallRules,
		ForwardingRules:    gcp.ListProjectForwardingRules,
		TargetProxies:      gcp.ListProjectTargetProxies,
		URLMaps:            gcp.ListProjectURLMaps,
		BackendServices:    gcp.ListProjectBackendServices,
		DNSZones:           gcp.ListProjectDNSZones,
		CloudRouters:       gcp.ListProjectCloudRouters,
		ServiceAttachments: gcp.ListProjectServiceAttachments,
		VPNGateways:        gcp.ListProjectVPNGateways,
		InstanceGroups:     gcp.ListProjectInstanceGroups,
		Reservations:       gcp.ListProjectReservations,
		Images:             gcp.ListProjectImages,
		InstanceTemplates:  gcp.ListProjectInstanceTemplates,
		Snapshots:          gcp.ListProjectSnapshots,
		CustomRoles:        gcp.ListProjectCustomRoles,

		ClusterWorkloads:  gcp.ListClusterWorkloads,
		ClusterNodes:      gcp.ListClusterNodes,
		ZoneDNSRecords:    gcp.ListZoneDNSRecords,
		BucketIAMBindings: gcp.ListBucketIAMPolicy,
	}
}

// gcpRelations resolves the relations graph from the cache the GCP
// fetchers fill.
func gcpRelations() RelationsFunc {
	return gcp.Relations
}

// gcpConsole wires the console deep links the GCP builders already
// know how to build, so the registry entry mirrors the fetchers: one
// builder per resource noun.
func gcpConsole() Console {
	return Console{
		Home:  "https://console.cloud.google.com/",
		Label: "GCP",
		Projects: func(r ConsoleRef) string {
			return providers.GCPProjectURL(r.ProjectID)
		},
		VMs: func(r ConsoleRef) string {
			return providers.GCPVMURL(r.ProjectID, r.Region, r.Name)
		},
		Disks: func(r ConsoleRef) string {
			return providers.GCPDiskURL(r.ProjectID, r.Region, r.Name)
		},
		Clusters: func(r ConsoleRef) string {
			return providers.GCPClusterURL(r.ProjectID, r.Region, r.Name)
		},
		Networks: func(r ConsoleRef) string {
			return providers.GCPNetworkURL(r.ProjectID, r.Name)
		},
		Subnets: func(r ConsoleRef) string {
			return providers.GCPSubnetworkURL(r.ProjectID, r.Region, r.Name)
		},
		Buckets: func(r ConsoleRef) string {
			return providers.GCPBucketURL(r.ProjectID, r.Name)
		},
		ServiceAccounts: func(r ConsoleRef) string {
			return providers.GCPServiceAccountURL(r.ProjectID, r.Name)
		},
		IAM: func(r ConsoleRef) string {
			return providers.GCPIAMURL(r.ProjectID)
		},
		Addresses: func(r ConsoleRef) string {
			return providers.GCPAddressesURL(r.ProjectID, r.Name)
		},
	}
}
