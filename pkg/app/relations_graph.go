package app

import (
	"fmt"
	"strings"

	"github.com/elferherrera/lazycloud/pkg/cloud"
	"github.com/elferherrera/lazycloud/pkg/providers"
)

// relationsRefFromRow maps the selected row of the current view to the
// relations graph focus. It goes through the view's resource func so
// the ref carries the typed payload's real project, name, and scope,
// never the string columns, which shift between the per-project and
// all-projects layouts.
func relationsRefFromRow(a *app) (providers.ResourceRef, bool) {
	row, _ := a.info.GetSelection()
	if row <= 0 || row >= a.info.GetRowCount() {
		return providers.ResourceRef{}, false
	}
	def := views[appState.ViewKind]
	if def.resource == nil {
		return providers.ResourceRef{}, false
	}
	res, err := def.resource(a, a.tableRowCells(row))
	if err != nil {
		return providers.ResourceRef{}, false
	}
	return refFromResource(res)
}

// refFromResource builds the graph focus from the typed payload. Views
// with no single-resource mapping (projects, IAM bindings, custom
// roles, public images, PSC) are left out on purpose.
func refFromResource(res any) (providers.ResourceRef, bool) {
	switch r := res.(type) {
	case *providers.VM:
		return providers.ResourceRef{Kind: providers.KindVM, Project: r.ProjectID, Zone: r.Zone, Name: r.Name}, true
	case *providers.Disk:
		return providers.ResourceRef{Kind: providers.KindDisk, Project: r.ProjectID, Zone: r.Zone, Name: r.Name}, true
	case *providers.Network:
		return providers.ResourceRef{Kind: providers.KindNetwork, Project: r.ProjectID, Name: r.Name}, true
	case *providers.Subnetwork:
		return providers.ResourceRef{Kind: providers.KindSubnet, Project: r.ProjectID, Region: r.Region, Name: r.Name}, true
	case *providers.ServiceAccount:
		return providers.ResourceRef{Kind: providers.KindSA, Project: r.ProjectID, Name: r.Email}, true
	case *providers.FirewallRule:
		return providers.ResourceRef{Kind: providers.KindFirewall, Project: r.ProjectID, Name: r.Name}, true
	case *providers.IPAddress:
		return providers.ResourceRef{Kind: providers.KindIP, Project: r.ProjectID, Region: r.Region, Name: r.Name}, true
	case *providers.LoadBalancer:
		return providers.ResourceRef{Kind: providers.KindLB, Project: r.Rule.ProjectID, Region: r.Rule.Region, Name: r.Rule.Name}, true
	case *providers.InstanceGroup:
		return providers.ResourceRef{Kind: providers.KindIG, Project: r.ProjectID, Zone: r.Zone, Name: r.Name}, true
	case *providers.InstanceTemplate:
		return providers.ResourceRef{Kind: providers.KindTemplate, Project: r.ProjectID, Region: r.Location, Name: r.Name}, true
	case *providers.Cluster:
		return providers.ResourceRef{Kind: providers.KindCluster, Project: r.ProjectID, Name: r.Name}, true
	case *providers.ClusterNodePool:
		return providers.ResourceRef{Kind: providers.KindNodePool, Project: appState.ClusterProject, Name: r.Name}, true
	case *providers.Workload:
		return providers.ResourceRef{Kind: providers.KindWorkload, Project: r.ProjectID, Name: r.Namespace + "/" + r.Name}, true
	case *providers.DNSZone:
		return providers.ResourceRef{Kind: providers.KindDNSZone, Project: r.ProjectID, Name: r.Name}, true
	case *providers.DNSRecord:
		return providers.ResourceRef{Kind: providers.KindDNSRecord, Project: r.ProjectID, Name: r.Name}, true
	case *providers.Snapshot:
		return providers.ResourceRef{Kind: providers.KindSnapshot, Project: r.ProjectID, Name: r.Name}, true
	case *providers.Image:
		return providers.ResourceRef{Kind: providers.KindImage, Project: r.ProjectID, Name: r.Name}, true
	case *providers.NetworkPeering:
		return providers.ResourceRef{Kind: providers.KindPeering, Project: r.ProjectID, Name: r.Name}, true
	case *providers.Route:
		return providers.ResourceRef{Kind: providers.KindRoute, Project: r.ProjectID, Name: r.Name}, true
	case *providers.Bucket:
		return providers.ResourceRef{Kind: providers.KindBucket, Project: r.ProjectID, Name: r.Name}, true
	case *providers.Reservation:
		return providers.ResourceRef{Kind: providers.KindReservation, Project: r.ProjectID, Zone: r.Zone, Name: r.Name}, true
	case *providers.VPNGateway:
		return providers.ResourceRef{Kind: providers.KindVPN, Project: r.ProjectID, Region: r.Region, Name: r.Name}, true
	}
	return providers.ResourceRef{}, false
}

// relationsGraphRowSelected reports whether the selection can reach a
// focus resource without loading anything: a row in range and a view
// whose resource func exists.
func relationsGraphRowSelected(a *app) bool {
	row, _ := a.info.GetSelection()
	return row > 0 && row < a.info.GetRowCount()
}

// showRelationsGraph opens the relations overlay for the selected
// row. "full" widens the walk from the neighbors view to the default
// full-graph depth. Relations resolve from the cache in microseconds,
// so the render runs synchronously instead of the async loading path.
func (a *app) showRelationsGraph(mode string) {
	focus, ok := relationsRefFromRow(a)
	if !ok {
		return
	}
	depth := 1
	title := "Relations"
	if mode == "full" {
		depth = fullGraphDepth
		title = "Relations (full)"
	}
	provider, err := cloud.Get("")
	if err != nil || provider.Relations == nil {
		a.statusText("[red]Relations not available for this cloud[-]")
		return
	}
	res, err := provider.Relations(a.cache, providers.RelationsRequest{Focus: focus, Depth: depth})
	if err != nil {
		a.statusText("[red]Failed to load relations: [-]" + err.Error())
		return
	}
	art := renderMermaidArt(relationsMermaid(focus, res), a.overlayArtWidth())
	if len(res.Edges) == 0 {
		art = "No relations found: " + focusLabel(focus) + "\n" + art
	}
	art = relationsFooter(res, art)
	overlay, text := a.newArtOverlay(fmt.Sprintf(" %s: %s ", title, focusLabel(focus)), art)
	a.pages.RemovePage("relations")
	a.pages.AddPage("relations", overlay, true, true)
	a.tapp.SetFocus(text)
}

// fullGraphDepth is where the full-graph walk stops when nothing else
// does first; the node budget usually beats it on hub-heavy graphs.
const fullGraphDepth = 4

// relationsFooter appends the honest-gap lines under the art: missing
// kinds first, truncation after, matching the overlay footer order.
func relationsFooter(res providers.RelationsResult, art string) string {
	if len(res.MissingKinds) > 0 {
		art = art + "\nnot fetched: " + strings.Join(res.MissingKinds, ", ")
	}
	if res.Truncated {
		art = art + fmt.Sprintf("\ngraph truncated at %d nodes", len(res.Edges)+countTruncationNodes(res.Edges))
	}
	return art
}

// countTruncationNodes counts the distinct nodes the edges touch,
// which is the budget number the truncation line names.
func countTruncationNodes(edges []providers.Relation) int {
	seen := map[providers.ResourceRef]bool{}
	for _, e := range edges {
		seen[e.From] = true
		seen[e.To] = true
	}
	return len(seen)
}

// overlayArtWidth is the render width for art overlays: the terminal
// width minus border padding, or the historical 80 when there is no
// screen yet.
func (a *app) overlayArtWidth() int {
	if a.screen == nil {
		return 80
	}
	width, _ := a.screen.Size()
	if width <= 2 {
		return 80
	}
	return width - 2
}

// focusLabel names the focus node the way the row views do: kind plus
// name, short enough for an overlay title.
func focusLabel(f providers.ResourceRef) string {
	if f.Name == "" {
		return f.Kind
	}
	return f.Kind + " " + f.Name
}

// relationsMermaid renders the graph edges as a mermaid graph TD
// source. Node ids are position-based so duplicate names across kinds
// never collide; the label carries the readable identity. Escaping
// follows the route hop chart's %q style.
func relationsMermaid(focus providers.ResourceRef, res providers.RelationsResult) string {
	var sb strings.Builder
	sb.WriteString("graph TD\n")
	fmt.Fprintf(&sb, "  n0[%q]\n", focusLabel(focus))
	ids := map[providers.ResourceRef]string{focus: "n0"}
	next := 1
	for _, e := range res.Edges {
		if _, ok := ids[e.To]; !ok {
			ids[e.To] = "n" + itoaRelations(next)
			next++
			fmt.Fprintf(&sb, "  %s[%q]\n", ids[e.To], focusLabel(e.To))
		}
		if e.Label == "" {
			fmt.Fprintf(&sb, "  %s --> %s\n", ids[e.From], ids[e.To])
			continue
		}
		fmt.Fprintf(&sb, "  %s -->|%s| %s\n", ids[e.From], e.Label, ids[e.To])
	}
	return sb.String()
}

func itoaRelations(i int) string {
	return fmt.Sprintf("%d", i)
}

// graphRefableView reports whether the current view can hand the
// graph a focus resource. Only the view kind matters here; the
// selected row itself is the enabled predicate's job.
func graphRefableView() bool {
	def := views[appState.ViewKind]
	if def.resource == nil {
		return false
	}
	switch appState.ViewKind {
	case viewProjects, viewIAM, viewIAMAll, viewBucketIAM, viewRoles, viewRolesAll,
		viewPublicImages, viewPSC, viewPSCAll, viewCloudRouters, viewCloudRoutersAll:
		return false
	}
	return true
}
