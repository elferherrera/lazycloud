package cloud

import (
	"testing"

	"github.com/elferherrera/lazycloud/pkg/providers"
)

func TestGCPConsoleLink(t *testing.T) {
	p, err := Get(GCP)
	if err != nil {
		t.Fatalf("Get(gcp): %v", err)
	}
	c := p.Console
	ref := ConsoleRef{ProjectID: "proj-1", Region: "europe-west2-b", Name: "res-1"}
	for _, tc := range []struct {
		kind string
		want string
	}{
		{ConsoleProjects, providers.GCPProjectURL("proj-1")},
		{ConsoleVMs, providers.GCPVMURL("proj-1", "europe-west2-b", "res-1")},
		{ConsoleDisks, providers.GCPDiskURL("proj-1", "europe-west2-b", "res-1")},
		{ConsoleClusters, providers.GCPClusterURL("proj-1", "europe-west2-b", "res-1")},
		{ConsoleNetworks, providers.GCPNetworkURL("proj-1", "res-1")},
		{ConsoleSubnets, providers.GCPSubnetworkURL("proj-1", "europe-west2-b", "res-1")},
		{ConsoleBuckets, providers.GCPBucketURL("proj-1", "res-1")},
		{ConsoleServiceAccounts, providers.GCPServiceAccountURL("proj-1", "res-1")},
		{ConsoleIAM, providers.GCPIAMURL("proj-1")},
		{ConsoleAddresses, providers.GCPAddressesURL("proj-1", "res-1")},
	} {
		if got := c.Link(tc.kind, ref); got != tc.want {
			t.Errorf("Link(%q) = %q, want %q", tc.kind, got, tc.want)
		}
	}
}

func TestNebiusConsoleLinkFallsBackHome(t *testing.T) {
	p, err := Get(Nebius)
	if err != nil {
		t.Fatalf("Get(nebius): %v", err)
	}
	c := p.Console
	ref := ConsoleRef{ProjectID: "proj-1", Region: "eu-north1", Name: "res-1"}
	kinds := []string{
		ConsoleProjects, ConsoleVMs, ConsoleDisks, ConsoleClusters,
		ConsoleNetworks, ConsoleSubnets, ConsoleBuckets,
		ConsoleServiceAccounts, ConsoleIAM, ConsoleAddresses,
		"unknown-kind",
	}
	for _, kind := range kinds {
		if got := c.Link(kind, ref); got != "https://console.nebius.com/" {
			t.Errorf("Link(%q) = %q, want the nebius home", kind, got)
		}
	}
}

func TestZeroConsoleLinkEmpty(t *testing.T) {
	c := Console{}
	if got := c.Link(ConsoleVMs, ConsoleRef{ProjectID: "p"}); got != "" {
		t.Errorf("Link = %q, want empty", got)
	}
}

func TestConsoleLinkEmptyBuilderFallsBackHome(t *testing.T) {
	c := Console{
		Home: "https://example.test/",
		VMs:  func(ConsoleRef) string { return "" },
	}
	if got := c.Link(ConsoleVMs, ConsoleRef{ProjectID: "p"}); got != c.Home {
		t.Errorf("Link with empty builder = %q, want home %q", got, c.Home)
	}
	c.VMs = func(ConsoleRef) string { return "https://example.test/vm" }
	if got := c.Link(ConsoleVMs, ConsoleRef{ProjectID: "p"}); got != "https://example.test/vm" {
		t.Errorf("Link with non-empty builder = %q, want the builder value", got)
	}
}

func TestRegisteredCloudsHaveConsoleHome(t *testing.T) {
	for _, name := range Names() {
		p, err := Get(name)
		if err != nil {
			t.Errorf("Get(%q): %v", name, err)
			continue
		}
		if p.Console.Home == "" {
			t.Errorf("%s has an empty console home", name)
		}
		if p.Console.Label == "" {
			t.Errorf("%s has an empty console label", name)
		}
	}
}
