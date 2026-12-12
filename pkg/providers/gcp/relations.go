package gcp

import (
	"strings"

	"github.com/elferherrera/lazycloud/pkg/providers"
)

// Relations walks the cached payloads and returns the edges around
// the focus resource. It reads the cache only: whatever was never
// fetched lands in MissingKinds instead of triggering a fetch, so the
// caller can name the gap. The kind switch is the whole GCP mapping;
// Nebius implements the same shape with its own vocabulary.
func Relations(cache *providers.Cache, req providers.RelationsRequest) (providers.RelationsResult, error) {
	r := resolver{cache: cache, project: req.Focus.Project, budget: req.NodeBudget}
	if r.budget <= 0 {
		r.budget = defaultNodeBudget
	}
	r.add(req.Focus) // the focus itself is never truncated away
	switch req.Focus.Kind {
	case providers.KindVM:
		r.vmEdges(req.Focus)
	case providers.KindDisk:
		r.diskEdges(req.Focus)
	case providers.KindNetwork:
		r.networkEdges(req.Focus)
	case providers.KindSA:
		r.saEdges(req.Focus)
	default:
		return providers.RelationsResult{}, nil
	}
	return providers.RelationsResult{Edges: r.edges, MissingKinds: r.missing()}, nil
}

// defaultNodeBudget keeps a graph legible in a terminal: mmaid lays
// out 10-30 nodes comfortably, so 25 plus truncation marking is the
// sane ceiling for the first cut.
const defaultNodeBudget = 25

type resolver struct {
	cache   *providers.Cache
	project string
	budget  int
	nodes   map[providers.ResourceRef]bool
	edges   []providers.Relation
	kinds   map[string]bool // kinds touched, even when empty
}

// add records a node, reporting whether the graph still has room.
func (r *resolver) add(n providers.ResourceRef) bool {
	if r.nodes == nil {
		r.nodes = map[providers.ResourceRef]bool{}
	}
	if r.nodes[n] {
		return true
	}
	if len(r.nodes) >= r.budget {
		return false
	}
	r.nodes[n] = true
	return true
}

// edge links two nodes when there is room for both, and always
// remembers which kinds took part so the missing report stays honest.
func (r *resolver) edge(from, to providers.ResourceRef, label string) {
	r.kinds[from.Kind] = true
	r.kinds[to.Kind] = true
	if !r.add(from) || !r.add(to) {
		return
	}
	r.edges = append(r.edges, providers.Relation{From: from, To: to, Label: label})
}

// recordKind notes a kind the resolver consulted, so a kind with rows
// in the cache but no edges to the focus is not reported missing.
func (r *resolver) recordKind(kind string) {
	if r.kinds == nil {
		r.kinds = map[string]bool{}
	}
	r.kinds[kind] = true
}

// missing lists the kinds with no cached rows at all: the honest
// "cannot draw what was never fetched" signal for the UI footer.
func (r *resolver) missing() []string {
	var missing []string
	for _, k := range []string{providers.KindVM, providers.KindDisk, providers.KindNetwork, providers.KindSubnet, providers.KindSA} {
		if r.kinds[k] {
			continue
		}
		if !r.cacheHasRows(k) {
			missing = append(missing, k)
		}
	}
	return missing
}

func (r *resolver) cacheHasRows(kind string) bool {
	var n int
	var err error
	switch kind {
	case providers.KindVM:
		vms, e := r.cache.ListVMs(r.project)
		n, err = len(vms), e
	case providers.KindDisk:
		disks, e := r.cache.ListDisks(r.project)
		n, err = len(disks), e
	case providers.KindNetwork:
		networks, e := r.cache.ListNetworks(r.project)
		n, err = len(networks), e
	case providers.KindSubnet:
		subnets, e := r.cache.ListSubnetworks(r.project)
		n, err = len(subnets), e
	case providers.KindSA:
		sas, e := r.cache.ListServiceAccounts(r.project)
		n, err = len(sas), e
	default:
		return true
	}
	return err == nil && n > 0
}

// networkNameFromURL trims a network/subnetwork self link down to
// the short name the cache stores ("projects/p/global/networks/default"
// -> "default"). Payloads carry full URLs; cache rows carry names.
func networkNameFromURL(url string) string {
	if url == "" {
		return ""
	}
	parts := strings.Split(url, "/")
	return parts[len(parts)-1]
}

func vmRef(project, zone, name string) providers.ResourceRef {
	return providers.ResourceRef{Kind: providers.KindVM, Project: project, Zone: zone, Name: name}
}

func diskRef(project, zone, name string) providers.ResourceRef {
	return providers.ResourceRef{Kind: providers.KindDisk, Project: project, Zone: zone, Name: name}
}

func networkRef(project, name string) providers.ResourceRef {
	return providers.ResourceRef{Kind: providers.KindNetwork, Project: project, Name: name}
}

func subnetRef(project, region, name string) providers.ResourceRef {
	return providers.ResourceRef{Kind: providers.KindSubnet, Project: project, Region: region, Name: name}
}

func saRef(project, email string) providers.ResourceRef {
	return providers.ResourceRef{Kind: providers.KindSA, Project: project, Name: email}
}

// vmEdges reads the VM's own payload first (subnet, network, disks,
// SAs are all inside it), then scans the other kinds it points at
// only to confirm they exist in the cache.
func (r *resolver) vmEdges(focus providers.ResourceRef) {
	r.recordKind(providers.KindVM)
	vm, err := r.cache.GetVM(focus.Project, focus.Zone, focus.Name)
	if err != nil || vm == nil {
		return
	}
	for i, iface := range vm.Interfaces {
		r.edge(focus, subnetRef(focus.Project, regionFromName(iface.Subnetwork), networkNameFromURL(iface.Subnetwork)), "nic"+itoa(i))
	}
	if vm.BootDisk != nil {
		r.edge(focus, diskRef(focus.Project, vm.Zone, vm.BootDisk.Name), "boot disk")
	}
	for _, d := range vm.DataDisks {
		r.edge(focus, diskRef(focus.Project, vm.Zone, d.Name), "disk")
	}
	for _, sa := range vm.ServiceAccounts {
		r.edge(focus, saRef(focus.Project, sa.Email), "service account")
	}
}

// diskEdges walks both directions: the payload names its source, and
// the cached VM list names the disk's users, so no extra fetch.
func (r *resolver) diskEdges(focus providers.ResourceRef) {
	r.recordKind(providers.KindDisk)
	disk, err := r.cache.GetDisk(focus.Project, focus.Zone, focus.Name)
	if err != nil || disk == nil {
		return
	}
	if disk.SourceImage != "" {
		r.edge(focus, providers.ResourceRef{Kind: "image", Project: focus.Project, Name: networkNameFromURL(disk.SourceImage)}, "source image")
	}
	for _, user := range disk.Users {
		r.edge(focus, vmRefFromURL(focus.Project, user), "attached to")
	}
}

// networkEdges fans out to the kinds scoped by the network: subnets,
// firewall rules, routes. The fan-out is capped by the node budget,
// which is what keeps a network focus from flooding the screen.
func (r *resolver) networkEdges(focus providers.ResourceRef) {
	r.recordKind(providers.KindNetwork)
	subnets, err := r.cache.ListSubnetworks(focus.Project)
	if err == nil {
		for _, s := range subnets {
			if networkNameFromURL(s.Network) == focus.Name {
				r.recordKind(providers.KindSubnet)
				r.edge(focus, subnetRef(focus.Project, s.Region, s.Name), "subnet")
			}
		}
	}
	firewalls, err := r.cache.ListFirewallRules(focus.Project)
	if err == nil {
		for _, f := range firewalls {
			if networkNameFromURL(f.Network) == focus.Name {
				r.recordKind(providers.KindFirewall)
				r.edge(focus, providers.ResourceRef{Kind: providers.KindFirewall, Project: focus.Project, Name: f.Name}, "firewall")
			}
		}
	}
	routes, err := r.cache.ListRoutes(focus.Project)
	if err == nil {
		for _, rt := range routes {
			if networkNameFromURL(rt.Network) == focus.Name {
				r.recordKind("route")
				r.edge(focus, providers.ResourceRef{Kind: "route", Project: focus.Project, Name: rt.Name}, "route")
			}
		}
	}
}

// saEdges scans the cached lists that can reference a service
// account: VM payloads carry their SA emails, IAM bindings carry
// members. Both directions from one scan pass.
func (r *resolver) saEdges(focus providers.ResourceRef) {
	vms, err := r.cache.ListVMs(focus.Project)
	if err == nil {
		r.recordKind(providers.KindVM)
		for _, vm := range vms {
			for _, sa := range vm.ServiceAccounts {
				if sa.Email == focus.Name {
					r.edge(focus, vmRef(focus.Project, vm.Zone, vm.Name), "used by")
					break
				}
			}
		}
	}
	bindings, err := r.cache.ListIAMBindings(focus.Project)
	if err == nil {
		r.recordKind("iam binding")
		for _, b := range bindings {
			if strings.HasSuffix(b.Member, focus.Name) || strings.Contains(b.Member, focus.Name) {
				r.edge(focus, providers.ResourceRef{Kind: "iam binding", Project: focus.Project, Name: b.Role}, "member of "+b.Role)
			}
		}
	}
}

// vmRefFromURL rebuilds a VM ref from a payload self link like
// "projects/p/zones/europe-west1-b/instances/web-1".
func vmRefFromURL(project, url string) providers.ResourceRef {
	parts := strings.Split(url, "/")
	ref := providers.ResourceRef{Kind: providers.KindVM, Project: project}
	for i := 0; i+1 < len(parts); i++ {
		switch parts[i] {
		case "zones":
			ref.Zone = parts[i+1]
		case "instances":
			ref.Name = parts[i+1]
		}
	}
	return ref
}

// regionFromName maps a zone ("europe-west1-b") or a region URL
// ("projects/p/regions/europe-west1/subnetworks/main") to the region
// ("europe-west1") subnet refs need.
func regionFromName(zoneOrURL string) string {
	if zoneOrURL == "" {
		return ""
	}
	parts := strings.Split(zoneOrURL, "/")
	for i := 0; i+1 < len(parts); i++ {
		if parts[i] == "regions" {
			return parts[i+1]
		}
	}
	name := parts[len(parts)-1]
	if i := strings.LastIndex(name, "-"); i > 0 {
		return name[:i]
	}
	return name
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	digits := ""
	for i > 0 {
		digits = string(rune('0'+i%10)) + digits
		i /= 10
	}
	return digits
}
