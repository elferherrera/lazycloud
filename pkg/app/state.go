package app

import (
	"github.com/rivo/tview"

	"github.com/elferherrera/lazycloud/pkg/cloud"
)

type viewKind string

const (
	viewProjects             viewKind = "projects"
	viewIPs                  viewKind = "ips"
	viewIPsAll               viewKind = "ips-all"
	viewNetworks             viewKind = "networks"
	viewNetworksAll          viewKind = "networks-all"
	viewPeerings             viewKind = "peerings"
	viewPeeringsAll          viewKind = "peerings-all"
	viewRoutes               viewKind = "routes"
	viewRoutesAll            viewKind = "routes-all"
	viewFirewalls            viewKind = "firewalls"
	viewFirewallsAll         viewKind = "firewalls-all"
	viewAccounts             viewKind = "accounts"
	viewAccountsAll          viewKind = "accounts-all"
	viewVMs                  viewKind = "vms"
	viewVMsAll               viewKind = "vms-all"
	viewBuckets              viewKind = "buckets"
	viewBucketsAll           viewKind = "buckets-all"
	viewLBs                  viewKind = "lbs"
	viewLBsAll               viewKind = "lbs-all"
	viewClusters             viewKind = "clusters"
	viewClustersAll          viewKind = "clusters-all"
	viewWorkloads            viewKind = "workloads"
	viewNodePools            viewKind = "nodepools"
	viewDNSZones             viewKind = "dns-zones"
	viewDNSZonesAll          viewKind = "dns-zones-all"
	viewDNSRecords           viewKind = "dns-records"
	viewCloudRouters         viewKind = "cloud-routers"
	viewCloudRoutersAll      viewKind = "cloud-routers-all"
	viewVPNs                 viewKind = "vpns"
	viewVPNsAll              viewKind = "vpns-all"
	viewPSC                  viewKind = "psc"
	viewPSCAll               viewKind = "psc-all"
	viewInstanceGroups       viewKind = "instance-groups"
	viewInstanceGroupsAll    viewKind = "instance-groups-all"
	viewReservations         viewKind = "reservations"
	viewReservationsAll      viewKind = "reservations-all"
	viewImages               viewKind = "images"
	viewImagesAll            viewKind = "images-all"
	viewPublicImages         viewKind = "public-images"
	viewInstanceTemplates    viewKind = "instance-templates"
	viewInstanceTemplatesAll viewKind = "instance-templates-all"
	viewDisks                viewKind = "disks"
	viewDisksAll             viewKind = "disks-all"
	viewSnapshots            viewKind = "snapshots"
	viewSnapshotsAll         viewKind = "snapshots-all"
	viewIAM                  viewKind = "iam"
	viewIAMAll               viewKind = "iam-all"
	viewBucketIAM            viewKind = "bucket-iam"
	viewRoles                viewKind = "roles"
	viewRolesAll             viewKind = "roles-all"
)

type cmdMode string

const (
	modeCmd    cmdMode = "cmd"
	modeFilter cmdMode = "filter"
)

type State struct {
	Name           string
	ProjectID      string
	ProjectNumber  string
	CmdMode        cmdMode
	ViewKind       viewKind
	PrevViewKind   viewKind
	AllProjects    bool
	Cluster        string
	ClusterProject string
	Zone           string
	ZoneProject    string
	Bucket         string
	BucketProject  string
	// Cloud is the active provider name, set once at boot and by
	// :cloud switches. Empty means gcp, the value every older state
	// has.
	Cloud string
}

var appState State

func renderSummary(summary *tview.TextView) {
	cloudName := appState.Cloud
	if cloudName == "" {
		cloudName = cloud.GCP
	}
	cloudLine := theme.summaryLabelTag() + "Cloud: " + theme.summaryTextTag() + cloudName
	if appState.AllProjects {
		summary.SetText(cloudLine + "\n" + theme.summaryLabelTag() + "Projects: " + theme.summaryTextTag() + "all")
		return
	}
	summary.SetText(
		cloudLine + "\n" +
			theme.summaryLabelTag() + "Name: " + theme.summaryTextTag() + appState.Name +
			"\n" + theme.summaryLabelTag() + "Project ID: " + theme.summaryTextTag() + appState.ProjectID +
			"\n" + theme.summaryLabelTag() + "Project Number: " + theme.summaryTextTag() + appState.ProjectNumber)
}

func ipsViewKind() viewKind {
	if appState.AllProjects {
		return viewIPsAll
	}
	return viewIPs
}

func networksViewKind() viewKind {
	if appState.AllProjects {
		return viewNetworksAll
	}
	return viewNetworks
}

func peeringsViewKind() viewKind {
	if appState.AllProjects {
		return viewPeeringsAll
	}
	return viewPeerings
}

func routesViewKind() viewKind {
	if appState.AllProjects {
		return viewRoutesAll
	}
	return viewRoutes
}

func firewallsViewKind() viewKind {
	if appState.AllProjects {
		return viewFirewallsAll
	}
	return viewFirewalls
}

func accountsViewKind() viewKind {
	if appState.AllProjects {
		return viewAccountsAll
	}
	return viewAccounts
}

func vmsViewKind() viewKind {
	if appState.AllProjects {
		return viewVMsAll
	}
	return viewVMs
}

func bucketsViewKind() viewKind {
	if appState.AllProjects {
		return viewBucketsAll
	}
	return viewBuckets
}

func lbsViewKind() viewKind {
	if appState.AllProjects {
		return viewLBsAll
	}
	return viewLBs
}

func clustersViewKind() viewKind {
	if appState.AllProjects {
		return viewClustersAll
	}
	return viewClusters
}

func dnsZonesViewKind() viewKind {
	if appState.AllProjects {
		return viewDNSZonesAll
	}
	return viewDNSZones
}

func cloudRoutersViewKind() viewKind {
	if appState.AllProjects {
		return viewCloudRoutersAll
	}
	return viewCloudRouters
}

func vpnsViewKind() viewKind {
	if appState.AllProjects {
		return viewVPNsAll
	}
	return viewVPNs
}

func pscViewKind() viewKind {
	if appState.AllProjects {
		return viewPSCAll
	}
	return viewPSC
}

func instanceGroupsViewKind() viewKind {
	if appState.AllProjects {
		return viewInstanceGroupsAll
	}
	return viewInstanceGroups
}

func reservationsViewKind() viewKind {
	if appState.AllProjects {
		return viewReservationsAll
	}
	return viewReservations
}

func imagesViewKind() viewKind {
	if appState.AllProjects {
		return viewImagesAll
	}
	return viewImages
}

func instanceTemplatesViewKind() viewKind {
	if appState.AllProjects {
		return viewInstanceTemplatesAll
	}
	return viewInstanceTemplates
}

func disksViewKind() viewKind {
	if appState.AllProjects {
		return viewDisksAll
	}
	return viewDisks
}

func snapshotsViewKind() viewKind {
	if appState.AllProjects {
		return viewSnapshotsAll
	}
	return viewSnapshots
}

func iamViewKind() viewKind {
	if appState.AllProjects {
		return viewIAMAll
	}
	return viewIAM
}

func rolesViewKind() viewKind {
	if appState.AllProjects {
		return viewRolesAll
	}
	return viewRoles
}
