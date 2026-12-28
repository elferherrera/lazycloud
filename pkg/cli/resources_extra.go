package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/elferherrera/lazycloud/pkg/providers"
)

// addOptionalNouns registers the per-project and global resources
// only some clouds have. A noun appears only when its fetcher is
// filled, so the active cloud's noun set stays honest and a nil
// fetcher can never reach a refresh.
func addOptionalNouns(registry map[string]resourceDef, f Fetchers) {
	if f.IPAddresses != nil {
		registry["ips"] = resourceDef{
			all:          genericAll((*providers.Cache).ListAllIPAddresses),
			project:      genericProject((*providers.Cache).ListIPAddresses),
			get:          getIPAddress,
			selectorHint: "project/name/address",
			refresh: func(c *providers.Cache, projectID, _ string) error {
				return refreshInto(c, projectID, f.IPAddresses, c.SaveIPAddresses)
			},
			headers:  []string{"Name", "Address", "Type", "Region", "Network", "Subnet", "Status", "Updated"},
			row:      ipRow,
			viewKind: "ips",
		}
	}
	if f.Peerings != nil {
		registry["peerings"] = resourceDef{
			all:          genericAll((*providers.Cache).ListAllNetworkPeerings),
			project:      genericProject((*providers.Cache).ListNetworkPeerings),
			get:          getNetworkPeering,
			selectorHint: "project/network/name",
			refresh: func(c *providers.Cache, projectID, _ string) error {
				return refreshInto(c, projectID, f.Peerings, c.SaveNetworkPeerings)
			},
			headers:  []string{"Network", "Peering", "Peer Network", "Peer Project", "State", "Route Exchange", "Updated"},
			row:      peeringRow,
			viewKind: "peerings",
		}
	}
	if f.Routes != nil {
		registry["routes"] = resourceDef{
			all:          genericAll((*providers.Cache).ListAllRoutes),
			project:      genericProject((*providers.Cache).ListRoutes),
			get:          getRoute,
			selectorHint: "project/name",
			refresh: func(c *providers.Cache, projectID, _ string) error {
				return refreshInto(c, projectID, f.Routes, c.SaveRoutes)
			},
			headers:  []string{"Name", "Network", "Destination", "Priority", "Next Hop Type", "Next Hop", "Description", "Updated"},
			row:      routeRow,
			viewKind: "routes",
		}
	}
	if f.Firewalls != nil {
		registry["firewalls"] = resourceDef{
			all:          genericAll((*providers.Cache).ListAllFirewallRules),
			project:      genericProject((*providers.Cache).ListFirewallRules),
			get:          getFirewallRule,
			selectorHint: "project/name",
			refresh: func(c *providers.Cache, projectID, _ string) error {
				return refreshInto(c, projectID, f.Firewalls, c.SaveFirewallRules)
			},
			headers:  []string{"Name", "Network", "Direction", "Priority", "Action", "Source", "Targets", "Updated"},
			row:      firewallRow,
			viewKind: "firewalls",
		}
	}
	if f.ForwardingRules != nil && f.TargetProxies != nil && f.URLMaps != nil && f.BackendServices != nil {
		registry["lbs"] = resourceDef{
			all:          genericAll((*providers.Cache).ListAllForwardingRules),
			project:      genericProject((*providers.Cache).ListForwardingRules),
			get:          getForwardingRule,
			selectorHint: "project/region/name",
			refresh:      refreshLBChain(f),
			headers:      []string{"Name", "IP:Port", "Region", "Protocol", "Scheme", "Target", "Updated"},
			row:          lbRow,
			viewKind:     "lbs",
		}
	}
	if f.ServiceAttachments != nil && f.ForwardingRules != nil {
		registry["psc"] = resourceDef{
			all:          allPSC,
			project:      projectPSC,
			get:          getPSC,
			selectorHint: "project/region/name",
			refresh:      refreshPSC(f),
			headers:      []string{"Type", "Name", "Region", "Target", "Target Project", "IP", "Connections", "Description", "Updated"},
			row:          pscRow,
			viewKind:     "psc",
		}
	}
	if f.DNSZones != nil {
		registry["dns-zones"] = resourceDef{
			all:          genericAll((*providers.Cache).ListAllDNSZones),
			project:      genericProject((*providers.Cache).ListDNSZones),
			get:          getDNSZone,
			selectorHint: "project/name",
			refresh: func(c *providers.Cache, projectID, _ string) error {
				return refreshInto(c, projectID, f.DNSZones, c.SaveDNSZones)
			},
			headers:  []string{"Name", "DNS Name", "Visibility", "Description", "Updated"},
			row:      dnsZoneRow,
			viewKind: "dns-zones",
		}
	}
	if f.CloudRouters != nil {
		registry["cloud-routers"] = resourceDef{
			all:          genericAll((*providers.Cache).ListAllCloudRouters),
			project:      genericProject((*providers.Cache).ListCloudRouters),
			get:          getCloudRouter,
			selectorHint: "project/region/name",
			refresh: func(c *providers.Cache, projectID, _ string) error {
				return refreshInto(c, projectID, f.CloudRouters, c.SaveCloudRouters)
			},
			headers:  []string{"Name", "Region", "Network", "ASN", "Peers", "NATs", "Description", "Updated"},
			row:      cloudRouterRow,
			viewKind: "cloud-routers",
		}
	}
	if f.VPNGateways != nil {
		registry["vpns"] = resourceDef{
			all:          genericAll((*providers.Cache).ListAllVPNGateways),
			project:      genericProject((*providers.Cache).ListVPNGateways),
			get:          getVPNGateway,
			selectorHint: "project/region/name",
			refresh: func(c *providers.Cache, projectID, _ string) error {
				return refreshInto(c, projectID, f.VPNGateways, c.SaveVPNGateways)
			},
			headers:  []string{"Type", "Name", "Region", "Network", "IPs", "Tunnels", "Description", "Updated"},
			row:      vpnRow,
			viewKind: "vpns",
		}
	}
	if f.InstanceGroups != nil {
		registry["instance-groups"] = resourceDef{
			all:          genericAll((*providers.Cache).ListAllInstanceGroups),
			project:      genericProject((*providers.Cache).ListInstanceGroups),
			get:          getInstanceGroup,
			selectorHint: "project/zone/name",
			refresh: func(c *providers.Cache, projectID, _ string) error {
				return refreshInto(c, projectID, f.InstanceGroups, c.SaveInstanceGroups)
			},
			headers:  []string{"Name", "Location", "Type", "Size", "Network", "Subnetwork", "Description", "Updated"},
			row:      instanceGroupRow,
			viewKind: "instance-groups",
		}
	}
	if f.Reservations != nil {
		registry["reservations"] = resourceDef{
			all:          genericAll((*providers.Cache).ListAllReservations),
			project:      genericProject((*providers.Cache).ListReservations),
			get:          getReservation,
			selectorHint: "project/zone/name",
			refresh: func(c *providers.Cache, projectID, _ string) error {
				return refreshInto(c, projectID, f.Reservations, c.SaveReservations)
			},
			headers:  []string{"Name", "Zone", "Machine Type", "Reserved", "In Use", "Share", "Status", "Description", "Updated"},
			row:      reservationRow,
			viewKind: "reservations",
		}
	}
	if f.Images != nil {
		registry["images"] = resourceDef{
			all:          genericAll((*providers.Cache).ListAllImages),
			project:      genericProject((*providers.Cache).ListImages),
			get:          getImage,
			selectorHint: "project/name",
			refresh: func(c *providers.Cache, projectID, _ string) error {
				return refreshInto(c, projectID, f.Images, c.SaveImages)
			},
			headers:  imageHeaders,
			row:      imageRow,
			viewKind: "images",
		}
		registry["public-images"] = resourceDef{
			all:          genericAll((*providers.Cache).ListPublicImages),
			project:      nil,
			get:          getImage,
			selectorHint: "project/name (the owning public image project)",
			refresh:      refreshPublicImages(f),
			headers:      withProjectColumn(imageHeaders),
			row:          publicImageRow,
			viewKind:     "public-images",
		}
	}
	if f.InstanceTemplates != nil {
		registry["instance-templates"] = resourceDef{
			all:          genericAll((*providers.Cache).ListAllInstanceTemplates),
			project:      genericProject((*providers.Cache).ListInstanceTemplates),
			get:          getInstanceTemplate,
			selectorHint: "project/location/name",
			refresh: func(c *providers.Cache, projectID, _ string) error {
				return refreshInto(c, projectID, f.InstanceTemplates, c.SaveInstanceTemplates)
			},
			headers:  templateHeaders,
			row:      instanceTemplateRow,
			viewKind: "instance-templates",
		}
	}
	if f.Snapshots != nil {
		registry["snapshots"] = resourceDef{
			all:          genericAll((*providers.Cache).ListAllSnapshots),
			project:      genericProject((*providers.Cache).ListSnapshots),
			get:          getSnapshot,
			selectorHint: "project/name",
			refresh: func(c *providers.Cache, projectID, _ string) error {
				return refreshInto(c, projectID, f.Snapshots, c.SaveSnapshots)
			},
			headers:  []string{"Name", "Disk", "Size GB", "Status", "Created", "Description", "Updated"},
			row:      snapshotRow,
			viewKind: "snapshots",
		}
	}
	if f.CustomRoles != nil {
		registry["roles"] = resourceDef{
			all:          genericAll((*providers.Cache).ListAllCustomRoles),
			project:      genericProject((*providers.Cache).ListCustomRoles),
			get:          getCustomRole,
			selectorHint: "project/name",
			refresh: func(c *providers.Cache, projectID, _ string) error {
				return refreshInto(c, projectID, f.CustomRoles, c.SaveCustomRoles)
			},
			headers:  []string{"Name", "Title", "Stage", "Permissions", "Description", "Updated"},
			row:      customRoleRow,
			viewKind: "roles",
		}
	}
}

// refreshLBChain fetches the four tables a load balancer row resolves
// through, mirroring the TUI's refresh: forwarding rules, target
// proxies, URL maps, backend services.
func refreshLBChain(f Fetchers) func(*providers.Cache, string, string) error {
	return func(c *providers.Cache, projectID, _ string) error {
		rules, err := f.ForwardingRules(projectID)
		if err != nil {
			return err
		}
		if err := c.SaveForwardingRules(projectID, rules); err != nil {
			return err
		}
		proxies, err := f.TargetProxies(projectID)
		if err != nil {
			return err
		}
		if err := c.SaveTargetProxies(projectID, proxies); err != nil {
			return err
		}
		maps, err := f.URLMaps(projectID)
		if err != nil {
			return err
		}
		if err := c.SaveURLMaps(projectID, maps); err != nil {
			return err
		}
		services, err := f.BackendServices(projectID)
		if err != nil {
			return err
		}
		return c.SaveBackendServices(projectID, services)
	}
}

// refreshPSC fetches both sides of the PSC surface, mirroring the
// TUI's fetch: service attachments plus the forwarding rules whose
// targets are service attachments.
func refreshPSC(f Fetchers) func(*providers.Cache, string, string) error {
	return func(c *providers.Cache, projectID, _ string) error {
		attachments, err := f.ServiceAttachments(projectID)
		if err != nil {
			return err
		}
		if err := c.SaveServiceAttachments(projectID, attachments); err != nil {
			return err
		}
		rules, err := f.ForwardingRules(projectID)
		if err != nil {
			return err
		}
		return c.SaveForwardingRules(projectID, rules)
	}
}

// refreshPublicImages walks the public image projects through the
// same images fetcher, saving each project's images separately;
// per-project failures join into one error, like partial refreshes.
func refreshPublicImages(f Fetchers) func(*providers.Cache, string, string) error {
	return func(c *providers.Cache, _, _ string) error {
		var errs []error
		for _, projectID := range providers.PublicImageProjects {
			items, err := f.Images(projectID)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", projectID, err))
				continue
			}
			if err := c.SaveImages(projectID, items); err != nil {
				return err
			}
		}
		return errors.Join(errs...)
	}
}

func getIPAddress(c *providers.Cache, sel []string) (any, error) {
	if len(sel) != 3 {
		return nil, errBadSelector
	}
	addresses, err := c.GetIPAddresses(sel[0], sel[1], sel[2])
	if err != nil {
		return nil, err
	}
	if len(addresses) == 0 {
		return nil, nil
	}
	return addresses[0], nil
}

func getNetworkPeering(c *providers.Cache, sel []string) (any, error) {
	if len(sel) != 3 {
		return nil, errBadSelector
	}
	p, err := c.GetNetworkPeering(sel[0], sel[1], sel[2])
	if err != nil || p == nil {
		return nil, err
	}
	return *p, nil
}

func getRoute(c *providers.Cache, sel []string) (any, error) {
	if len(sel) != 2 {
		return nil, errBadSelector
	}
	r, err := c.GetRoute(sel[0], sel[1])
	if err != nil || r == nil {
		return nil, err
	}
	return *r, nil
}

func getFirewallRule(c *providers.Cache, sel []string) (any, error) {
	if len(sel) != 2 {
		return nil, errBadSelector
	}
	r, err := c.GetFirewallRule(sel[0], sel[1])
	if err != nil || r == nil {
		return nil, err
	}
	return *r, nil
}

func getForwardingRule(c *providers.Cache, sel []string) (any, error) {
	if len(sel) != 3 {
		return nil, errBadSelector
	}
	r, err := c.GetForwardingRule(sel[0], sel[1], sel[2])
	if err != nil || r == nil {
		return nil, err
	}
	return *r, nil
}

func getDNSZone(c *providers.Cache, sel []string) (any, error) {
	if len(sel) != 2 {
		return nil, errBadSelector
	}
	z, err := c.GetDNSZone(sel[0], sel[1])
	if err != nil || z == nil {
		return nil, err
	}
	return *z, nil
}

func getCloudRouter(c *providers.Cache, sel []string) (any, error) {
	if len(sel) != 3 {
		return nil, errBadSelector
	}
	r, err := c.GetCloudRouter(sel[0], sel[1], sel[2])
	if err != nil || r == nil {
		return nil, err
	}
	return *r, nil
}

func getVPNGateway(c *providers.Cache, sel []string) (any, error) {
	if len(sel) != 3 {
		return nil, errBadSelector
	}
	g, err := c.GetVPNGateway(sel[0], sel[1], sel[2])
	if err != nil || g == nil {
		return nil, err
	}
	return *g, nil
}

func getInstanceGroup(c *providers.Cache, sel []string) (any, error) {
	if len(sel) != 3 {
		return nil, errBadSelector
	}
	g, err := c.GetInstanceGroup(sel[0], sel[1], sel[2])
	if err != nil || g == nil {
		return nil, err
	}
	return *g, nil
}

func getReservation(c *providers.Cache, sel []string) (any, error) {
	if len(sel) != 3 {
		return nil, errBadSelector
	}
	r, err := c.GetReservation(sel[0], sel[1], sel[2])
	if err != nil || r == nil {
		return nil, err
	}
	return *r, nil
}

func getImage(c *providers.Cache, sel []string) (any, error) {
	if len(sel) != 2 {
		return nil, errBadSelector
	}
	i, err := c.GetImage(sel[0], sel[1])
	if err != nil || i == nil {
		return nil, err
	}
	return *i, nil
}

func getInstanceTemplate(c *providers.Cache, sel []string) (any, error) {
	if len(sel) != 3 {
		return nil, errBadSelector
	}
	t, err := c.GetInstanceTemplate(sel[0], sel[1], sel[2])
	if err != nil || t == nil {
		return nil, err
	}
	return *t, nil
}

func getSnapshot(c *providers.Cache, sel []string) (any, error) {
	if len(sel) != 2 {
		return nil, errBadSelector
	}
	s, err := c.GetSnapshot(sel[0], sel[1])
	if err != nil || s == nil {
		return nil, err
	}
	return *s, nil
}

func getCustomRole(c *providers.Cache, sel []string) (any, error) {
	if len(sel) != 2 {
		return nil, errBadSelector
	}
	r, err := c.GetCustomRole(sel[0], sel[1])
	if err != nil || r == nil {
		return nil, err
	}
	return *r, nil
}

// getPSC resolves one PSC row by selector: an attachment first, then
// a forwarding rule whose target is a service attachment, the same
// both-sides shape the list builds.
func getPSC(c *providers.Cache, sel []string) (any, error) {
	if len(sel) != 3 {
		return nil, errBadSelector
	}
	sa, err := c.GetServiceAttachment(sel[0], sel[1], sel[2])
	if err != nil {
		return nil, err
	}
	if sa != nil {
		return *sa, nil
	}
	r, err := c.GetForwardingRule(sel[0], sel[1], sel[2])
	if err != nil || r == nil {
		return nil, err
	}
	if r.TargetKind != "serviceAttachments" {
		return nil, nil
	}
	return *r, nil
}

// allPSC lists both PSC sides across every project: service
// attachments plus endpoint forwarding rules.
func allPSC(c *providers.Cache) ([]any, error) {
	return combinePSC(c, func() ([]providers.ServiceAttachment, error) { return c.ListAllServiceAttachments() },
		func() ([]providers.ForwardingRule, error) { return c.ListAllForwardingRules() })
}

// projectPSC lists both PSC sides for one project.
func projectPSC(c *providers.Cache, projectID string) ([]any, error) {
	return combinePSC(c, func() ([]providers.ServiceAttachment, error) { return c.ListServiceAttachments(projectID) },
		func() ([]providers.ForwardingRule, error) { return c.ListForwardingRules(projectID) })
}

func combinePSC(c *providers.Cache, attachments func() ([]providers.ServiceAttachment, error), rules func() ([]providers.ForwardingRule, error)) ([]any, error) {
	items, err := attachments()
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(items))
	for _, sa := range items {
		out = append(out, sa)
	}
	list, err := rules()
	if err != nil {
		return nil, err
	}
	for _, r := range list {
		if r.TargetKind == "serviceAttachments" {
			out = append(out, r)
		}
	}
	return out, nil
}

func ipRow(v any) []string {
	a := v.(providers.IPAddress)
	return []string{a.Name, a.Address, a.AddressType, a.Region, a.Network, a.Subnetwork, a.Status, formatUpdatedAt(a.UpdatedAt)}
}

func peeringRow(v any) []string {
	p := v.(providers.NetworkPeering)
	return []string{p.Network, p.Name, p.PeerNetwork, p.PeerProject, p.State, peeringRouteExchange(p), formatUpdatedAt(p.UpdatedAt)}
}

// peeringRouteExchange summarises the route exchange settings the way
// the TUI's Route Exchange column does.
func peeringRouteExchange(p providers.NetworkPeering) string {
	parts := make([]string, 0, 3)
	if p.ExchangeSubnetRoutes {
		parts = append(parts, "subnets")
	}
	if p.ExportCustomRoutes {
		parts = append(parts, "export-custom")
	}
	if p.ImportCustomRoutes {
		parts = append(parts, "import-custom")
	}
	return strings.Join(parts, ",")
}

func routeRow(v any) []string {
	r := v.(providers.Route)
	return []string{r.Name, r.Network, r.DestRange, strconv.FormatInt(r.Priority, 10), r.NextHopKind, r.NextHop, r.Description, formatUpdatedAt(r.UpdatedAt)}
}

func firewallRow(v any) []string {
	r := v.(providers.FirewallRule)
	return []string{r.Name, r.Network, r.Direction, strconv.FormatInt(r.Priority, 10), r.Action, r.Source, r.Targets, formatUpdatedAt(r.UpdatedAt)}
}

func lbRow(v any) []string {
	r := v.(providers.ForwardingRule)
	target := r.Target
	if r.TargetKind != "" {
		target = r.TargetKind + "/" + r.Target
	}
	return []string{r.Name, ipPort(r.IPAddress, r.PortRange), r.Region, r.Protocol, r.Scheme, target, formatUpdatedAt(r.UpdatedAt)}
}

func ipPort(address, portRange string) string {
	if address == "" {
		return portRange
	}
	if portRange == "" {
		return address
	}
	return address + ":" + portRange
}

func dnsZoneRow(v any) []string {
	z := v.(providers.DNSZone)
	return []string{z.Name, z.DNSName, z.Visibility, z.Description, formatUpdatedAt(z.UpdatedAt)}
}

func cloudRouterRow(v any) []string {
	r := v.(providers.CloudRouter)
	return []string{r.Name, r.Region, r.Network, strconv.FormatUint(uint64(r.BGPASN), 10), strconv.Itoa(len(r.Peers)), strconv.Itoa(len(r.NATs)), r.Description, formatUpdatedAt(r.UpdatedAt)}
}

func vpnRow(v any) []string {
	g := v.(providers.VPNGateway)
	return []string{g.Type, g.Name, g.Region, g.Network, strings.Join(g.IPs, ","), strconv.Itoa(len(g.Tunnels)), g.Description, formatUpdatedAt(g.UpdatedAt)}
}

func pscRow(v any) []string {
	switch r := v.(type) {
	case providers.ServiceAttachment:
		return []string{"attachment", r.Name, r.Region, r.TargetService, "", "", strconv.Itoa(len(r.Connections)), r.Description, formatUpdatedAt(r.UpdatedAt)}
	case providers.ForwardingRule:
		return []string{"endpoint", r.Name, r.Region, r.Target, gcpTargetProject(r.TargetURL), r.IPAddress, "", gcpTargetRef(r), formatUpdatedAt(r.UpdatedAt)}
	}
	panic(fmt.Sprintf("pscRow: unsupported type %T", v))
}

// gcpTargetProject extracts the owning project from a service
// attachment URL the same way the GCP adapter and the TUI's PSC view
// do.
func gcpTargetProject(targetURL string) string {
	if i := strings.Index(targetURL, "projects/"); i >= 0 {
		rest := targetURL[i+len("projects/"):]
		if j := strings.Index(rest, "/"); j > 0 {
			return rest[:j]
		}
	}
	return ""
}

// gcpTargetRef renders the full attachment reference of an endpoint
// row, like the TUI's Description column for endpoints.
func gcpTargetRef(r providers.ForwardingRule) string {
	if r.TargetURL == "" {
		return r.Target
	}
	return r.TargetURL
}

func instanceGroupRow(v any) []string {
	g := v.(providers.InstanceGroup)
	return []string{g.Name, g.Zone, g.Type, strconv.FormatInt(int64(g.Size), 10), g.Network, g.Subnetwork, g.Description, formatUpdatedAt(g.UpdatedAt)}
}

func reservationRow(v any) []string {
	r := v.(providers.Reservation)
	return []string{r.Name, r.Zone, r.MachineType, strconv.FormatInt(r.Count, 10), strconv.FormatInt(r.InUseCount, 10), r.ShareType, r.Status, r.Description, formatUpdatedAt(r.UpdatedAt)}
}

// imageHeaders is shared by the images and public-images nouns, whose
// rows differ only in the trailing project column.
var imageHeaders = []string{"Name", "Family", "Status", "Size GB", "Location", "Source", "Created", "Description", "Updated"}

func imageRow(v any) []string {
	i := v.(providers.Image)
	return []string{i.Name, i.Family, i.Status, strconv.FormatInt(i.SizeGB, 10), i.StorageLocation, i.Source, formatUpdatedAt(i.CreatedAt), i.Description, formatUpdatedAt(i.UpdatedAt)}
}

func publicImageRow(v any) []string {
	return append(imageRow(v), v.(providers.Image).ProjectID)
}

// templateHeaders matches the TUI's instance template columns.
var templateHeaders = []string{"Name", "Location", "Machine Type", "Boot Image", "Disk GB", "Disk Type", "Network", "Subnetwork", "Description", "Updated"}

func instanceTemplateRow(v any) []string {
	t := v.(providers.InstanceTemplate)
	bootImage, diskGB, diskType := templateBootDisk(t)
	network, subnet := "", ""
	if len(t.Interfaces) > 0 {
		network = t.Interfaces[0].Network
		subnet = t.Interfaces[0].Subnetwork
	}
	return []string{t.Name, t.Location, t.MachineType, bootImage, diskGB, diskType, network, subnet, t.Description, formatUpdatedAt(t.UpdatedAt)}
}

// templateBootDisk summarises the boot disk the way the TUI's Boot
// Image, Disk GB and Disk Type columns do: the disk flagged boot,
// falling back to the first.
func templateBootDisk(t providers.InstanceTemplate) (string, string, string) {
	var boot *providers.InstanceTemplateDisk
	for i := range t.Disks {
		if t.Disks[i].Boot {
			boot = &t.Disks[i]
			break
		}
	}
	if boot == nil && len(t.Disks) > 0 {
		boot = &t.Disks[0]
	}
	if boot == nil {
		return "", "", ""
	}
	return boot.SourceImage, strconv.FormatInt(boot.DiskSizeGB, 10), boot.DiskType
}

func snapshotRow(v any) []string {
	s := v.(providers.Snapshot)
	return []string{s.Name, s.SourceDisk, strconv.FormatInt(s.SizeGB, 10), s.Status, formatUpdatedAt(s.CreatedAt), s.Description, formatUpdatedAt(s.UpdatedAt)}
}

func customRoleRow(v any) []string {
	r := v.(providers.CustomRole)
	return []string{r.Name, r.Title, r.Stage, strconv.Itoa(len(r.Permissions)), r.Description, formatUpdatedAt(r.UpdatedAt)}
}
