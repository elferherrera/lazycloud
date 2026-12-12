package gcp

import (
	"net"
	"strings"

	"github.com/elferherrera/lazycloud/pkg/providers"
)

// Relations walks the cached payloads and returns the edges around
// the focus resource. It reads the cache only: whatever was never
// fetched lands in MissingKinds instead of triggering a fetch, so the
// caller can name the gap. Depth 1 is the neighbors view; each extra
// depth expands the previous frontier through the same one-hop
// resolvers, and the node budget is the real cap: when it stops the
// walk early, Truncated says so.
// The one-hop funcs emit edges from their focus outward; reverse
// links (say, which VMs use a SA) only appear when the scanned kind is
// itself the focus node, so a multi-hop walk stays a tree-ish DAG.
func Relations(cache *providers.Cache, req providers.RelationsRequest) (providers.RelationsResult, error) {
	r := resolver{cache: cache, project: req.Focus.Project, budget: req.NodeBudget}
	if r.budget <= 0 {
		r.budget = defaultNodeBudget
	}
	depth := req.Depth
	if depth < 1 {
		depth = 1
	}
	r.add(req.Focus) // the focus itself is never truncated away
	frontier := []providers.ResourceRef{req.Focus}
	for d := 0; d < depth && len(frontier) > 0; d++ {
		var next []providers.ResourceRef
		for _, node := range frontier {
			before := make(map[providers.ResourceRef]bool, len(r.nodes))
			for n := range r.nodes {
				before[n] = true
			}
			r.resolveOne(node)
			// Nodes this hop linked for the first time are the next
			// frontier; the graph is budget-capped, so the snapshot copy
			// stays small.
			for n := range r.nodes {
				if !before[n] {
					next = append(next, n)
				}
			}
		}
		frontier = next
	}
	return providers.RelationsResult{Edges: r.edges, MissingKinds: r.missing(), Truncated: r.truncated}, nil
}

// resolveOne runs the focus-kind switch for one node of the walk.
func (r *resolver) resolveOne(focus providers.ResourceRef) {
	switch focus.Kind {
	case providers.KindVM:
		r.vmEdges(focus)
	case providers.KindDisk:
		r.diskEdges(focus)
	case providers.KindNetwork:
		r.networkEdges(focus)
	case providers.KindSA:
		r.saEdges(focus)
	case providers.KindSubnet:
		r.subnetEdges(focus)
	case providers.KindFirewall:
		r.firewallEdges(focus)
	case providers.KindIP:
		r.ipEdges(focus)
	case providers.KindLB:
		r.lbEdges(focus)
	case providers.KindIG:
		r.igEdges(focus)
	case providers.KindTemplate:
		r.templateEdges(focus)
	case providers.KindCluster:
		r.clusterEdges(focus)
	case providers.KindNodePool:
		r.nodepoolEdges(focus)
	case providers.KindWorkload:
		r.workloadEdges(focus)
	case providers.KindDNSZone:
		r.dnszoneEdges(focus)
	case providers.KindDNSRecord:
		r.dnsrecordEdges(focus)
	case providers.KindSnapshot:
		r.snapshotEdges(focus)
	case providers.KindImage:
		r.imageEdges(focus)
	case providers.KindPeering:
		r.peeringEdges(focus)
	case providers.KindRoute:
		routeEdges(r, focus)
	case providers.KindBucket:
		r.bucketEdges(focus)
	case providers.KindReservation:
		r.reservationEdges(focus)
	case providers.KindVPN:
		r.vpnEdges(focus)
	}
}

// defaultNodeBudget keeps a graph legible in a terminal: mmaid lays
// out 10-30 nodes comfortably, so 25 plus truncation marking is the
// sane ceiling for the first cut.
const defaultNodeBudget = 25

type resolver struct {
	cache     *providers.Cache
	project   string
	budget    int
	nodes     map[providers.ResourceRef]bool
	edges     []providers.Relation
	kinds     map[string]bool // kinds touched, even when empty
	truncated bool            // budget rejected at least one node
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
	r.recordKind(from.Kind)
	r.recordKind(to.Kind)
	if !r.add(from) || !r.add(to) {
		if len(r.nodes) >= r.budget {
			r.truncated = true
		}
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
	allKinds := []string{providers.KindVM, providers.KindDisk, providers.KindNetwork, providers.KindSubnet, providers.KindSA,
		providers.KindFirewall, providers.KindRoute, providers.KindPeering, providers.KindVPN,
		providers.KindIP, providers.KindLB, providers.KindIG, providers.KindTemplate,
		providers.KindCluster, providers.KindNodePool, providers.KindWorkload,
		providers.KindDNSZone, providers.KindDNSRecord, providers.KindSnapshot, providers.KindImage,
		providers.KindBucket, providers.KindReservation}
	for _, k := range allKinds {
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
	case providers.KindFirewall:
		rules, e := r.cache.ListFirewallRules(r.project)
		n, err = len(rules), e
	case providers.KindRoute:
		routes, e := r.cache.ListRoutes(r.project)
		n, err = len(routes), e
	case providers.KindPeering:
		peerings, e := r.cache.ListNetworkPeerings(r.project)
		n, err = len(peerings), e
	case providers.KindVPN:
		gateways, e := r.cache.ListVPNGateways(r.project)
		n, err = len(gateways), e
	case providers.KindIP:
		ips, e := r.cache.ListIPAddresses(r.project)
		n, err = len(ips), e
	case providers.KindLB:
		rules, e := r.cache.ListForwardingRules(r.project)
		n, err = len(rules), e
	case providers.KindIG:
		groups, e := r.cache.ListInstanceGroups(r.project)
		n, err = len(groups), e
	case providers.KindTemplate:
		templates, e := r.cache.ListInstanceTemplates(r.project)
		n, err = len(templates), e
	case providers.KindCluster:
		clusters, e := r.cache.ListClusters(r.project)
		n, err = len(clusters), e
	case providers.KindNodePool, providers.KindWorkload:
		// Node pools live inside cluster payloads and workloads are
		// per-cluster rows; a cluster row means the kind is reachable.
		clusters, e := r.cache.ListClusters(r.project)
		n, err = len(clusters), e
	case providers.KindDNSZone:
		zones, e := r.cache.ListDNSZones(r.project)
		n, err = len(zones), e
	case providers.KindDNSRecord:
		records, e := r.cache.ListAllDNSRecords()
		n = 0
		for _, rec := range records {
			if rec.ProjectID == r.project {
				n++
			}
		}
		err = e
	case providers.KindSnapshot:
		snapshots, e := r.cache.ListSnapshots(r.project)
		n, err = len(snapshots), e
	case providers.KindImage:
		images, e := r.cache.ListImages(r.project)
		n, err = len(images), e
	case providers.KindBucket:
		buckets, e := r.cache.ListBuckets(r.project)
		n, err = len(buckets), e
	case providers.KindReservation:
		reservations, e := r.cache.ListReservations(r.project)
		n, err = len(reservations), e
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

// subnetEdges points back at the owning network and scans cached VM
// interfaces for NICs wired to this subnet.
func (r *resolver) subnetEdges(focus providers.ResourceRef) {
	subnet, err := r.cache.GetSubnetwork(focus.Project, focus.Region, focus.Name)
	if err != nil || subnet == nil {
		r.recordKind(providers.KindSubnet)
		return
	}
	if subnet.Network != "" {
		r.recordKind(providers.KindNetwork)
		r.edge(focus, networkRef(focus.Project, networkNameFromURL(subnet.Network)), "network")
	}
	vms, err := r.cache.ListVMs(focus.Project)
	if err == nil {
		r.recordKind(providers.KindVM)
		for _, vm := range vms {
			for _, iface := range vm.Interfaces {
				if iface.Subnetwork != "" && networkNameFromURL(iface.Subnetwork) == focus.Name {
					r.edge(focus, vmRef(focus.Project, vm.Zone, vm.Name), "nic")
					break
				}
			}
		}
	}
}

// firewallEdges links the rule to its network plus the SA targets the
// payload names. Tag targets stay unlabeled nodes; there is no cached
// kind for a tag.
func (r *resolver) firewallEdges(focus providers.ResourceRef) {
	rule, err := r.cache.GetFirewallRule(focus.Project, focus.Name)
	if err != nil || rule == nil {
		r.recordKind(providers.KindFirewall)
		return
	}
	if rule.Network != "" {
		r.recordKind(providers.KindNetwork)
		r.edge(focus, networkRef(focus.Project, networkNameFromURL(rule.Network)), "network")
	}
	if rule.Targets == "" {
		return
	}
	for _, target := range strings.Split(rule.Targets, ",") {
		if strings.HasPrefix(target, "serviceAccount:") {
			r.recordKind(providers.KindSA)
			r.edge(focus, saRef(focus.Project, strings.TrimPrefix(target, "serviceAccount:")), "target sa")
		}
	}
}

// ipEdges finds the forwarding rules holding the address (by address
// or name) and the VM NICs that carry it, the same match the route hop
// chart uses.
func (r *resolver) ipEdges(focus providers.ResourceRef) {
	rules, err := r.cache.ListForwardingRules(focus.Project)
	if err == nil {
		r.recordKind(providers.KindLB)
		for _, rule := range rules {
			if rule.IPAddress == focus.Name || rule.Name == focus.Name || rule.IPAddress == r.ipByRef(focus) {
				r.edge(focus, providers.ResourceRef{Kind: providers.KindLB, Project: focus.Project, Region: rule.Region, Name: rule.Name}, "forwarding rule")
			}
		}
	}
	vms, err := r.cache.ListVMs(focus.Project)
	if err == nil {
		r.recordKind(providers.KindVM)
		for _, vm := range vms {
			for _, iface := range vm.Interfaces {
				if iface.InternalIP == focus.Name || iface.ExternalIP == focus.Name {
					r.edge(focus, vmRef(focus.Project, vm.Zone, vm.Name), "nic")
					break
				}
			}
		}
	}
}

// ipByRef resolves an address-focused ref to the cached IPAddress
// payload so rules matched by name can be linked by address too.
func (r *resolver) ipByRef(focus providers.ResourceRef) string {
	ips, err := r.cache.ListIPAddresses(focus.Project)
	if err != nil {
		return ""
	}
	for _, ip := range ips {
		if ip.Name == focus.Name || ip.Address == focus.Name {
			return ip.Address
		}
	}
	return ""
}

// lbEdges walks the cached forwarding-rule chain through
// ResolveLoadBalancer down to the backend groups, mirroring the route
// hop chart's lbBackendsMermaid walk.
func (r *resolver) lbEdges(focus providers.ResourceRef) {
	r.recordKind(providers.KindLB)
	lb, err := r.cache.ResolveLoadBalancer(focus.Project, focus.Region, focus.Name)
	if err != nil || lb == nil {
		return
	}
	for _, svc := range lb.BackendServices {
		svcRef := providers.ResourceRef{Kind: "backend service", Project: focus.Project, Region: svc.Region, Name: svc.Name}
		r.edge(focus, svcRef, "backend service")
		for _, b := range svc.Backends {
			if b.Group == "" {
				continue
			}
			group := networkNameFromURL(b.Group)
			ref := providers.ResourceRef{Kind: providers.KindIG, Project: focus.Project, Name: group}
			// NEG backend groups are zone-scoped; the URL carries the
			// zone when it is there.
			parts := strings.Split(b.Group, "/")
			for i := 0; i+1 < len(parts); i++ {
				if parts[i] == "zones" {
					ref.Zone = parts[i+1]
				}
				if parts[i] == "regions" {
					ref.Region = parts[i+1]
				}
			}
			r.edge(svcRef, ref, "backend group")
		}
	}
}

// igEdges reads the group's own payload for template and subnet, then
// scans backend services for backends pointing at it.
func (r *resolver) igEdges(focus providers.ResourceRef) {
	group, err := r.cache.GetInstanceGroup(focus.Project, focus.Zone, focus.Name)
	if err != nil || group == nil {
		r.recordKind(providers.KindIG)
		return
	}
	if group.Template != "" {
		r.recordKind(providers.KindTemplate)
		r.edge(focus, providers.ResourceRef{Kind: providers.KindTemplate, Project: focus.Project, Region: regionFromName(group.Zone), Name: networkNameFromURL(group.Template)}, "template")
	}
	if group.Subnetwork != "" {
		r.recordKind(providers.KindSubnet)
		r.edge(focus, subnetRef(focus.Project, regionFromName(group.Subnetwork), networkNameFromURL(group.Subnetwork)), "subnet")
	}
	services, err := r.cache.ListBackendServices(focus.Project)
	if err == nil {
		r.recordKind("backend service")
		for _, svc := range services {
			for _, b := range svc.Backends {
				if networkNameFromURL(b.Group) == focus.Name {
					r.edge(focus, providers.ResourceRef{Kind: "backend service", Project: focus.Project, Region: svc.Region, Name: svc.Name}, "backend of")
					break
				}
			}
		}
	}
}

// templateEdges names the boot image from the first boot disk, then
// scans instance groups for ones launched from it.
func (r *resolver) templateEdges(focus providers.ResourceRef) {
	tpl, err := r.cache.GetInstanceTemplate(focus.Project, focus.Zone, focus.Name)
	if err != nil || tpl == nil {
		// The ref may carry no location, or a zone where the template
		// is regional; fall back to a name match over the cached list.
		templates, e := r.cache.ListInstanceTemplates(focus.Project)
		if e != nil {
			r.recordKind(providers.KindTemplate)
			return
		}
		for i := range templates {
			if templates[i].Name == focus.Name {
				tpl = &templates[i]
				break
			}
		}
		if tpl == nil {
			r.recordKind(providers.KindTemplate)
			return
		}
	}
	for _, d := range tpl.Disks {
		if d.Boot && d.SourceImage != "" {
			r.recordKind(providers.KindImage)
			r.edge(focus, providers.ResourceRef{Kind: providers.KindImage, Project: focus.Project, Name: networkNameFromURL(d.SourceImage)}, "source image")
		}
	}
	groups, err := r.cache.ListInstanceGroups(focus.Project)
	if err == nil {
		r.recordKind(providers.KindIG)
		for _, g := range groups {
			if networkNameFromURL(g.Template) == focus.Name {
				r.edge(focus, providers.ResourceRef{Kind: providers.KindIG, Project: focus.Project, Zone: g.Zone, Name: g.Name}, "instance group")
			}
		}
	}
}

// clusterEdges fans out to the node pools embedded in the payload and
// scans workloads for the ones owned by this cluster.
func (r *resolver) clusterEdges(focus providers.ResourceRef) {
	cluster, err := r.cache.GetCluster(focus.Project, focus.Name)
	if err != nil || cluster == nil {
		r.recordKind(providers.KindCluster)
		return
	}
	for _, np := range cluster.NodePools {
		r.recordKind(providers.KindNodePool)
		r.edge(focus, providers.ResourceRef{Kind: providers.KindNodePool, Project: focus.Project, Name: np.Name}, "node pool")
	}
	nodes, err := r.cache.ListClusterNodes(focus.Project, focus.Name)
	if err == nil && len(nodes) > 0 {
		r.recordKind(providers.KindVM)
		for _, n := range nodes {
			// ClusterNode carries no zone; the VM ref stays zoneless
			// rather than guessing one from the cluster location.
			r.edge(focus, vmRef(focus.Project, "", n.Name), "node")
		}
	}
	workloads, err := r.cache.ListAllWorkloads()
	if err == nil {
		for _, w := range workloads {
			if w.ProjectID == focus.Project && w.Cluster == focus.Name {
				r.recordKind(providers.KindWorkload)
				r.edge(focus, providers.ResourceRef{Kind: providers.KindWorkload, Project: focus.Project, Name: w.Namespace + "/" + w.Name}, "workload")
			}
		}
	}
}

// nodepoolEdges links back to the cluster and to the node VMs via the
// gke- name prefix, no heuristics beyond the exact prefix match.
func (r *resolver) nodepoolEdges(focus providers.ResourceRef) {
	r.recordKind(providers.KindNodePool)
	clusters, err := r.cache.ListClusters(focus.Project)
	if err == nil {
		r.recordKind(providers.KindCluster)
		for _, c := range clusters {
			for _, np := range c.NodePools {
				if np.Name == focus.Name {
					r.edge(focus, providers.ResourceRef{Kind: providers.KindCluster, Project: focus.Project, Name: c.Name}, "cluster")
					r.nodepoolVMEEdges(focus, "gke-"+c.Name+"-"+focus.Name+"-")
					return
				}
			}
		}
	}
}

// nodepoolVMEEdges scans the cached VMs for node names carrying the
// gke prefix; no heuristic beyond the exact prefix match.
func (r *resolver) nodepoolVMEEdges(focus providers.ResourceRef, prefix string) {
	vms, err := r.cache.ListVMs(focus.Project)
	if err != nil {
		return
	}
	r.recordKind(providers.KindVM)
	for _, vm := range vms {
		if strings.HasPrefix(vm.Name, prefix) {
			r.edge(focus, vmRef(focus.Project, vm.Zone, vm.Name), "node")
		}
	}
}

// workloadEdges names the owning cluster and the pods the payload
// already carries; pods are plain name nodes, no cached kind behind
// them beyond the workload row itself.
func (r *resolver) workloadEdges(focus providers.ResourceRef) {
	namespace, name := splitWorkloadRef(focus.Name)
	workloads, err := r.cache.ListAllWorkloads()
	if err != nil {
		return
	}
	for _, w := range workloads {
		if w.ProjectID != focus.Project || w.Namespace != namespace || w.Name != name {
			continue
		}
		r.recordKind(providers.KindWorkload)
		if w.Cluster != "" {
			r.recordKind(providers.KindCluster)
			r.edge(focus, providers.ResourceRef{Kind: providers.KindCluster, Project: focus.Project, Name: w.Cluster}, "cluster")
		}
		for _, pod := range w.Pods {
			r.edge(focus, providers.ResourceRef{Kind: providers.KindPod, Project: focus.Project, Name: pod}, "pod")
		}
	}
}

// splitWorkloadRef unpacks the "namespace/name" node label the
// workload rows use, since the cache keys on all five fields.
func splitWorkloadRef(ref string) (namespace, name string) {
	if i := strings.LastIndex(ref, "/"); i > 0 {
		return ref[:i], ref[i+1:]
	}
	return ref, ""
}

// dnszoneEdges lists the records of the zone; zones and records are
// fetched as a pair, so a missing record set is the honest gap signal.
func (r *resolver) dnszoneEdges(focus providers.ResourceRef) {
	r.recordKind(providers.KindDNSZone)
	records, err := r.cache.ListZoneDNSRecords(focus.Project, focus.Name)
	if err != nil {
		return
	}
	r.recordKind(providers.KindDNSRecord)
	for _, rec := range records {
		r.edge(focus, providers.ResourceRef{Kind: providers.KindDNSRecord, Project: focus.Project, Name: rec.Name}, "record "+rec.Type)
	}
}

// dnsrecordEdges links the record to its zone and string-matches the
// rrdata against cached IP addresses.
func (r *resolver) dnsrecordEdges(focus providers.ResourceRef) {
	records := dnsRecordsWithName(r, focus)
	if len(records) == 0 {
		return
	}
	r.recordKind(providers.KindDNSRecord)
	for _, rec := range records {
		if rec.Zone != "" {
			r.recordKind(providers.KindDNSZone)
			r.edge(focus, providers.ResourceRef{Kind: providers.KindDNSZone, Project: focus.Project, Name: rec.Zone}, "zone")
		}
	}
	ips, err := r.cache.ListIPAddresses(focus.Project)
	if err != nil {
		return
	}
	r.recordKind(providers.KindIP)
	for _, rec := range records {
		for _, data := range rec.Data {
			for _, ip := range ips {
				if data == ip.Address {
					r.edge(focus, providers.ResourceRef{Kind: providers.KindIP, Project: focus.Project, Region: ip.Region, Name: ip.Name}, "resolves to")
				}
			}
		}
	}
}

// dnsRecordsWithName finds the cached rows carrying the focused
// record name so the rrdata match does not guess the zone.
func dnsRecordsWithName(r *resolver, focus providers.ResourceRef) []providers.DNSRecord {
	zones, err := r.cache.ListDNSZones(focus.Project)
	if err != nil {
		return nil
	}
	var found []providers.DNSRecord
	for _, z := range zones {
		records, err := r.cache.ListZoneDNSRecords(focus.Project, z.Name)
		if err != nil {
			continue
		}
		for _, rec := range records {
			if rec.Name == focus.Name {
				found = append(found, rec)
			}
		}
	}
	return found
}

// snapshotEdges and imageEdges read the source straight from the
// payload; no reverse scan is cached.
func (r *resolver) snapshotEdges(focus providers.ResourceRef) {
	snapshot, err := r.cache.GetSnapshot(focus.Project, focus.Name)
	if err != nil || snapshot == nil {
		r.recordKind(providers.KindSnapshot)
		return
	}
	if snapshot.SourceDisk != "" {
		r.recordKind(providers.KindDisk)
		r.edge(focus, diskRef(focus.Project, zoneFromURL(snapshot.SourceDisk), networkNameFromURL(snapshot.SourceDisk)), "source disk")
	}
}

// zoneFromURL pulls the zone out of a self link like
// "projects/p/zones/europe-west1-b/disks/web-1-boot"; empty when the
// link is not zonal.
func zoneFromURL(url string) string {
	parts := strings.Split(url, "/")
	for i := 0; i+1 < len(parts); i++ {
		if parts[i] == "zones" {
			return parts[i+1]
		}
	}
	return ""
}

func (r *resolver) imageEdges(focus providers.ResourceRef) {
	image, err := r.cache.GetImage(focus.Project, focus.Name)
	if err != nil || image == nil {
		r.recordKind(providers.KindImage)
		return
	}
	if image.Source == "" {
		return
	}
	name := networkNameFromURL(image.Source)
	// The source string is a self link; its path names which kind it
	// points at.
	switch {
	case strings.Contains(image.Source, "/snapshots/"):
		r.recordKind(providers.KindSnapshot)
		r.edge(focus, providers.ResourceRef{Kind: providers.KindSnapshot, Project: focus.Project, Name: name}, "source snapshot")
	case strings.Contains(image.Source, "/disks/"):
		r.recordKind(providers.KindDisk)
		r.edge(focus, providers.ResourceRef{Kind: providers.KindDisk, Project: focus.Project, Name: name}, "source disk")
	}
}

// peeringEdges draws the two sides of the peering: the local network
// and the peer, both from the payload.
func (r *resolver) peeringEdges(focus providers.ResourceRef) {
	peerings, err := r.cache.ListNetworkPeerings(focus.Project)
	if err != nil {
		r.recordKind(providers.KindPeering)
		return
	}
	for _, p := range peerings {
		if p.Name != focus.Name {
			continue
		}
		r.recordKind(providers.KindPeering)
		if p.Network != "" {
			r.recordKind(providers.KindNetwork)
			r.edge(focus, networkRef(focus.Project, networkNameFromURL(p.Network)), "network")
		}
		if p.PeerNetwork != "" {
			r.recordKind(providers.KindNetwork)
			r.edge(focus, providers.ResourceRef{Kind: providers.KindNetwork, Project: p.PeerProject, Name: networkNameFromURL(p.PeerNetwork)}, "peer network")
		}
	}
}

// routeEdges links the route to its network and, when the next hop is
// an IP, to the VMs and forwarding rules carrying it. Same match as the
// route hop chart, cache-only.
func routeEdges(r *resolver, focus providers.ResourceRef) {
	route, err := r.cache.GetRoute(focus.Project, focus.Name)
	if err != nil || route == nil {
		r.recordKind(providers.KindRoute)
		return
	}
	if route.Network != "" {
		r.recordKind(providers.KindNetwork)
		r.edge(focus, networkRef(focus.Project, networkNameFromURL(route.Network)), "network")
	}
	if net.ParseIP(route.NextHop) == nil {
		return
	}
	if vms, err := r.cache.ListVMs(focus.Project); err == nil {
		r.recordKind(providers.KindVM)
		for _, vm := range vms {
			for _, iface := range vm.Interfaces {
				if iface.InternalIP == route.NextHop || iface.ExternalIP == route.NextHop {
					r.edge(focus, vmRef(focus.Project, vm.Zone, vm.Name), "next hop")
					break
				}
			}
		}
	}
	if rules, err := r.cache.ListForwardingRules(focus.Project); err == nil {
		r.recordKind(providers.KindLB)
		for _, rule := range rules {
			if rule.IPAddress == route.NextHop {
				r.edge(focus, providers.ResourceRef{Kind: providers.KindLB, Project: focus.Project, Region: rule.Region, Name: rule.Name}, "next hop")
			}
		}
	}
}

// bucketEdges scans the bucket IAM bindings for members; each member
// row becomes a node so the graph shows who holds what role.
func (r *resolver) bucketEdges(focus providers.ResourceRef) {
	r.recordKind(providers.KindBucket)
	bindings, err := r.cache.ListBucketIAMBindings(focus.Project, focus.Name)
	if err != nil {
		return
	}
	for _, b := range bindings {
		if b.Member == "" {
			continue
		}
		name := b.Member
		if strings.HasPrefix(b.Member, "serviceAccount:") {
			r.recordKind(providers.KindSA)
			name = strings.TrimPrefix(b.Member, "serviceAccount:")
		}
		r.edge(focus, saRef(focus.Project, name), "grant "+b.Role)
	}
}

// reservationEdges links the commitment when the payload carries one.
// The reverse VM edge needs a reservationAffinity field the VM struct
// does not have, so it stays out until the struct grows one.
func (r *resolver) reservationEdges(focus providers.ResourceRef) {
	reservation, err := r.cache.GetReservation(focus.Project, focus.Zone, focus.Name)
	if err != nil || reservation == nil {
		r.recordKind(providers.KindReservation)
		return
	}
	if reservation.Commitment != "" {
		r.edge(focus, providers.ResourceRef{Kind: "commitment", Project: focus.Project, Zone: focus.Zone, Name: networkNameFromURL(reservation.Commitment)}, "commitment")
	}
}

// vpnEdges draws the gateway's network and the tunnels embedded in
// the payload.
func (r *resolver) vpnEdges(focus providers.ResourceRef) {
	gateway, err := r.cache.GetVPNGateway(focus.Project, focus.Region, focus.Name)
	if err != nil || gateway == nil {
		r.recordKind(providers.KindVPN)
		return
	}
	if gateway.Network != "" {
		r.recordKind(providers.KindNetwork)
		r.edge(focus, networkRef(focus.Project, networkNameFromURL(gateway.Network)), "network")
	}
	for _, tunnel := range gateway.Tunnels {
		r.edge(focus, providers.ResourceRef{Kind: "vpn tunnel", Project: focus.Project, Region: focus.Region, Name: tunnel.Name}, "tunnel")
	}
}
