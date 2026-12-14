package app

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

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
	case providers.IPAddress:
		return providers.ResourceRef{Kind: providers.KindIP, Project: r.ProjectID, Region: r.Region, Name: r.Name}, true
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

// relationsGraphKeys is the input capture of the relations page's
// focused art view. The global capture runs first and hands this page
// every key except Esc (escapePressed closes the page), so Tab, Backtab,
// Space, Enter, Backspace, ? and arrows are handled or passed to the
// art view for native scrolling.
func (a *app) relationsGraphKeys(event *tcell.EventKey) *tcell.EventKey {
	switch event.Key() {
	case tcell.KeyTab:
		a.cycleGraphEdge(1)
		return nil
	case tcell.KeyBacktab:
		a.cycleGraphEdge(-1)
		return nil
	case tcell.KeyRune:
		if event.Rune() == ' ' {
			a.jumpGraphEdge()
			return nil
		}
		if event.Rune() == '?' {
			a.toggleHelp()
			return nil
		}
	case tcell.KeyEnter:
		a.openGraphEdgeTarget()
		return nil
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		a.backGraphFocus()
		return nil
	}
	return event
}

// cycleGraphEdge moves the edge selection, wrapping at both ends. The
// art repaints too: the selected edge carries the selection colors, so
// a footer-only refresh would leave a stale highlight behind. The
// footer runs first so it still updates without a screen, where the
// art repaint steps aside.
func (a *app) cycleGraphEdge(dir int) {
	if len(a.graphEdges) == 0 {
		return
	}
	a.graphEdgeIdx = (a.graphEdgeIdx + dir + len(a.graphEdges)) % len(a.graphEdges)
	a.renderRelationsFooter()
	a.rerenderRelationsGraph()
}

// backGraphFocus pops the jump history and re-centers the graph on the
// previous node. An empty history leaves the graph where it is.
func (a *app) backGraphFocus() {
	if len(a.graphHistory) == 0 {
		return
	}
	prev := a.graphHistory[len(a.graphHistory)-1]
	a.graphHistory = a.graphHistory[:len(a.graphHistory)-1]
	a.showRelationsGraphFor(prev, a.graphMode)
}

// jumpGraphEdge moves the graph focus to the other end of the selected
// edge and re-renders the page centered on it, recording the node it
// left so Backspace can return. The resolver read is cache-only and
// synchronous, same call pattern as opening the page.
func (a *app) jumpGraphEdge() {
	if len(a.graphEdges) == 0 {
		return
	}
	target := graphEdgeOther(a.graphEdges[a.graphEdgeIdx], a.graphFocus)
	if target == a.graphFocus {
		return
	}
	a.graphHistory = append(a.graphHistory, a.graphFocus)
	a.showRelationsGraphFor(target, a.graphMode)
}

// openGraphEdgeTarget opens the selected edge's target node in the view
// that lists it and selects its row. Kinds without a view get a status
// flash instead of a silent no-op.
func (a *app) openGraphEdgeTarget() {
	if len(a.graphEdges) == 0 {
		return
	}
	target := graphEdgeOther(a.graphEdges[a.graphEdgeIdx], a.graphFocus)
	kind, ok := graphViewKinds[target.Kind]
	if !ok {
		a.statusInfo("no view for this kind")
		return
	}
	viewKind := kind()
	if _, listed := views[viewKind]; !listed {
		return
	}
	if target.Project != "" && target.Project != appState.ProjectID {
		appState.ProjectID = target.Project
	}
	if target.Zone != "" {
		appState.Zone = target.Zone
	}
	a.setView(viewKind)
	a.pages.RemovePage("relations")
	a.tapp.SetFocus(a.info)
	for row := 1; row < a.info.GetRowCount(); row++ {
		if cell := a.info.GetCell(row, 0); cell != nil && cell.Text == target.Name {
			a.info.Select(row, 0)
			break
		}
	}
}

// graphViewKinds maps relations kinds to the view kind listing them.
// A missing entry or a nil func means Enter has nowhere to land. The
// all-projects variants stay reachable through each viewKind helper,
// which reads appState.AllProjects.
var graphViewKinds = map[string]func() viewKind{
	providers.KindVM:          vmsViewKind,
	providers.KindDisk:        disksViewKind,
	providers.KindNetwork:     networksViewKind,
	providers.KindSubnet:      subnetsViewKind,
	providers.KindSA:          accountsViewKind,
	providers.KindBucket:      bucketsViewKind,
	providers.KindFirewall:    firewallsViewKind,
	providers.KindIP:          ipsViewKind,
	providers.KindLB:          lbsViewKind,
	providers.KindCluster:     clustersViewKind,
	providers.KindNodePool:    func() viewKind { return viewNodePools },
	providers.KindWorkload:    func() viewKind { return viewWorkloads },
	providers.KindDNSZone:     dnsZonesViewKind,
	providers.KindDNSRecord:   func() viewKind { return viewDNSRecords },
	providers.KindRoute:       routesViewKind,
	providers.KindSnapshot:    snapshotsViewKind,
	providers.KindImage:       imagesViewKind,
	providers.KindReservation: reservationsViewKind,
	providers.KindVPN:         vpnsViewKind,
}

// subnetsViewKind mirrors the per-kind helpers in state.go: the firewall
// view nests subnets, so the graph has no subnet rows of its own.
func subnetsViewKind() viewKind {
	return firewallsViewKind()
}

// graphEdgeOther returns the end of e that is not from, or the empty ref
// when neither end matches (never happens with focus-filtered edges).
func graphEdgeOther(e providers.Relation, from providers.ResourceRef) providers.ResourceRef {
	if e.From == from {
		return e.To
	}
	return e.From
}

// renderRelationsFooter paints the footer lines: the focus node, the
// selected edge, and the key hints. When the art is wider than the box,
// a scroll hint line says so before the key hints.
func (a *app) renderRelationsFooter() {
	if a.relationsFooter == nil {
		return
	}
	text := focusLabel(a.graphFocus) + "\n"
	if len(a.graphEdges) == 0 {
		text += "no edges\n"
	} else {
		edge := a.graphEdges[a.graphEdgeIdx]
		label := edge.Label
		if label == "" {
			label = "edge"
		}
		target := graphEdgeOther(edge, a.graphFocus)
		text += fmt.Sprintf("%d/%d: %s -> %s\n", a.graphEdgeIdx+1, len(a.graphEdges), label, focusLabel(target))
	}
	if a.graphArtTooWide() {
		text += "graph wider than screen, arrows scroll\n"
	}
	text += "tab/shift-tab edges, space jump, enter open target, backspace back, f full graph, esc close"
	a.relationsFooter.SetText(text)
}

// graphArtTooWide reports whether the rendered art's widest line exceeds
// the page box width, so off-screen content gets announced instead of
// silently clipped.
func (a *app) graphArtTooWide() bool {
	if a.relationsArt == nil {
		return false
	}
	_, _, w, _ := a.relationsArt.GetRect()
	if w <= 0 {
		return false
	}
	for _, line := range strings.Split(a.relationsArt.GetText(true), "\n") {
		if utf8.RuneCountInString(line) > w {
			return true
		}
	}
	return false
}

// graphColorsEnabled is the settings toggle behind Graph.Colors; on by
// default, off strips the color tags from the graph art.
var graphColorsEnabled = true

// graphFocusEdges keeps the edges touching focus, in resolver order,
// and drops self loops.
func graphFocusEdges(focus providers.ResourceRef, res providers.RelationsResult) []providers.Relation {
	var edges []providers.Relation
	for _, e := range res.Edges {
		if e.From == e.To {
			continue
		}
		if e.From == focus || e.To == focus {
			edges = append(edges, e)
		}
	}
	return edges
}

// graphKindColors maps relations kinds to tcell named colors for the
// graph art. Distinct hues for the kinds that share a graph often;
// unrelated kinds may repeat a color but neighbors never do.
var graphKindColors = map[string]string{
	providers.KindVM:          "green",
	providers.KindDisk:        "dodgerblue",
	providers.KindSubnet:      "gold",
	providers.KindIP:          "cyan",
	providers.KindSA:          "magenta",
	providers.KindBucket:      "yellow",
	providers.KindLB:          "orange",
	providers.KindCluster:     "aqua",
	providers.KindDNSZone:     "violet",
	providers.KindDNSRecord:   "blueviolet",
	providers.KindRoute:       "khaki",
	providers.KindFirewall:    "firebrick",
	providers.KindNetwork:     "deepskyblue",
	providers.KindNodePool:    "turquoise",
	providers.KindWorkload:    "lime",
	providers.KindReservation: "gray",
	providers.KindIG:          "coral",
	providers.KindTemplate:    "lightpink",
	providers.KindSnapshot:    "steelblue",
	providers.KindImage:       "slategray",
	providers.KindPeering:     "goldenrod",
	providers.KindVPN:         "orchid",
}

// graphEdgeColor colors arrows and edge labels.
const graphEdgeColor = "lightslategray"

// graphArrowGlyphs are the arrow glyphs mmaid draws between boxes.
var graphArrowGlyphs = map[rune]bool{
	'►': true,
	'◄': true,
	'▲': true,
	'▼': true,
}

// colorizeRelationsArt adds tview color tags to the rendered art. Node
// label lines take the node's kind color, arrow glyphs and edge label
// lines take the edge color; box borders and structure stay untagged.
// Every line and glyph is escaped first, so labels carrying brackets
// or [x] chunks never turn into accidental tags. labels maps the exact
// node label text (as generated in the mermaid source) to its kind.
// The selected edge label and the focus node label carry the theme's
// active row colors, the classic terminal selection look, and that
// highlight survives colors off so the state never depends on the
// color setting.
func colorizeRelationsArt(art string, labels map[string]string, edges []providers.Relation, selected providers.Relation, focusNode providers.ResourceRef, colorsOn bool) string {
	edgeLabels := map[string]string{}
	if colorsOn {
		for _, e := range edges {
			if e.Label != "" {
				edgeLabels[e.Label] = graphEdgeColor
			}
		}
	}
	if selected.Label != "" {
		edgeLabels[selected.Label] = graphSelectionTag()
	}
	hiliteLabels := map[string]string{}
	if focusNode.Name != "" {
		hiliteLabels[focusLabel(focusNode)] = graphSelectionTag()
		// The plain kind color would tie with the selection tag on
		// map iteration order, so the plain entry steps aside.
		delete(labels, focusLabel(focusNode))
	}
	if !colorsOn {
		labels = nil
	}
	lines := strings.Split(art, "\n")
	for i, line := range lines {
		lines[i] = colorizeRelationsLine(line, labels, edgeLabels, hiliteLabels, selected, colorsOn)
	}
	return strings.Join(lines, "\n")
}

// colorizeRelationsLine colors one art line. mmaid often packs several
// nodes or edge labels on one row, so every occurrence of a known label
// gets tagged in place, leftmost first, and arrow glyphs get the edge
// color. Everything between tags stays escaped and plain. Arrows on a
// row that carries the selected edge label take the selection tag, so
// the selected edge is visible in the picture, not just the footer.
func colorizeRelationsLine(line string, labels map[string]string, edgeLabels map[string]string, hiliteLabels map[string]string, selected providers.Relation, colorsOn bool) string {
	var sb strings.Builder
	// mmaid drops the label and the arrow glyph on neighboring rows with
	// no mapping between them, so the whole line carrying the selected
	// edge label counts as the selected edge's row.
	arrowSelected := selected.Label != "" && strings.Contains(line, selected.Label)
	for len(line) > 0 {
		best, bestColor, bestLen := "", "", 0
		for label, color := range labels {
			if l := graphLabelAt(line, label); l > bestLen {
				best, bestColor, bestLen = label, color, l
			}
		}
		for label, color := range edgeLabels {
			if l := graphLabelAt(line, label); l > bestLen {
				best, bestColor, bestLen = label, color, l
			}
		}
		for label, color := range hiliteLabels {
			if l := graphLabelAt(line, label); l > bestLen {
				best, bestColor, bestLen = label, color, l
			}
		}
		if bestLen > 0 {
			if _, isEdge := edgeLabels[best]; isEdge {
				arrowSelected = best == selected.Label
			}
			// [-] resets only the foreground, so a selection tag with a
			// background would bleed over the rest of the line. [-:-]
			// resets both slots and keeps the theme background.
			sb.WriteString("[" + bestColor + "]" + tview.Escape(best) + "[-:-]")
			line = line[bestLen:]
			continue
		}
		r, size := utf8.DecodeRuneInString(line)
		if graphArrowGlyphs[r] {
			color := graphEdgeColor
			if !colorsOn {
				color = ""
			}
			if arrowSelected {
				color = graphSelectionTag()
			}
			if color != "" {
				sb.WriteString("[" + color + "]" + string(r) + "[-:-]")
			} else {
				sb.WriteString(string(r))
			}
			line = line[size:]
			continue
		}
		sb.WriteString(tview.Escape(line[:size]))
		line = line[size:]
	}
	return sb.String()
}

// graphSelectionTag is the theme's active row colors as a tview tag,
// text on the selection background. Whatever the theme packs, the graph
// highlight matches how tables mark their selected row.
func graphSelectionTag() string {
	return theme.activeRowText + ":" + theme.activeRowBackground
}

// graphLabelAt returns len(label) when line starts with label, else 0.
// Longest-match-first is handled by the caller comparing lengths.
func graphLabelAt(line, label string) int {
	if strings.HasPrefix(line, label) {
		return len(label)
	}
	return 0
}

// relationsNodeLabels collects the label text of every node in the
// graph, keyed for the colorizer: label to color name. Kinds without a
// color entry are omitted, so their labels stay plain. When two nodes
// share a label text, the later edge order wins.
func relationsNodeLabels(res providers.RelationsResult) map[string]string {
	labels := map[string]string{}
	for _, e := range res.Edges {
		for _, ref := range []providers.ResourceRef{e.From, e.To} {
			if color, ok := graphKindColors[ref.Kind]; ok {
				labels[focusLabel(ref)] = color
			}
		}
	}
	return labels
}

// showRelationsGraph opens the relations page for the selected row.
// "full" widens the walk from the neighbors view to the default
// full-graph depth. Relations resolve from the cache in microseconds,
// so the render runs synchronously instead of the async loading path.
func (a *app) showRelationsGraph(mode string) {
	focus, ok := relationsRefFromRow(a)
	if !ok {
		a.statusInfo("no graph for this row")
		return
	}
	a.showRelationsGraphFor(focus, mode)
}

// showRelationsGraphFor centers the relations page on focus. Every
// navigation step ends here with a fresh resolver read, so graph state
// never goes stale: the edges are re-derived from the cache on each
// focus change and nothing is cached beyond the render itself.
func (a *app) showRelationsGraphFor(focus providers.ResourceRef, mode string) {
	depth := 1
	if mode == "full" {
		depth = fullGraphDepth
	}
	provider, err := cloud.Get(appState.Cloud)
	if err != nil || provider.Relations == nil {
		a.statusText("[red]Relations not available for this cloud[-]")
		return
	}
	prevFocus := a.graphFocus
	res, err := provider.Relations(a.cache, providers.RelationsRequest{Focus: focus, Depth: depth})
	if err != nil {
		a.statusText("[red]Failed to load relations: [-]" + err.Error())
		return
	}
	a.graphFocus = focus
	if focus != prevFocus {
		a.graphEdgeIdx = 0
	}
	a.graphEdges = graphFocusEdges(focus, res)
	a.graphMode = mode
	art := renderMermaidArt(relationsMermaid(focus, res), a.overlayArtWidth())
	if a.screen != nil {
		a.graphRenderedWidth, _ = a.screen.Size()
	}
	if len(res.Edges) == 0 {
		art = "No relations found: " + focusLabel(focus) + "\n" + art
	}
	art = relationsFooterLines(res, art)
	art = colorizeRelationsArt(art, relationsNodeLabels(res), res.Edges, a.selectedGraphEdge(), focus, graphColorsEnabled)
	if a.relationsArt == nil {
		a.buildRelationsPage()
	}
	a.relationsArt.SetTitle(fmt.Sprintf(" %s: %s ", graphTitle(mode), focusLabel(focus)))
	a.relationsArt.SetText(art)
	a.renderRelationsFooter()
	a.pages.RemovePage("relations")
	a.pages.AddPage("relations", a.relationsPage(), true, true)
	a.tapp.SetFocus(a.relationsArt)
}

// rerenderRelationsGraph redraws the current focus for the current
// terminal width without touching the page stack or focus, because the
// resize hook calls it from inside Application.draw where those tview
// calls would deadlock on the UI lock.
func (a *app) rerenderRelationsGraph() {
	if a.screen == nil || a.relationsArt == nil {
		return
	}
	w, _ := a.screen.Size()
	a.graphRenderedWidth = w
	depth := 1
	if a.graphMode == "full" {
		depth = fullGraphDepth
	}
	provider, err := cloud.Get(appState.Cloud)
	if err != nil || provider.Relations == nil {
		return
	}
	res, err := provider.Relations(a.cache, providers.RelationsRequest{Focus: a.graphFocus, Depth: depth})
	if err != nil {
		return
	}
	a.graphEdges = graphFocusEdges(a.graphFocus, res)
	if a.graphEdgeIdx >= len(a.graphEdges) {
		a.graphEdgeIdx = 0
	}
	art := renderMermaidArt(relationsMermaid(a.graphFocus, res), a.overlayArtWidth())
	if len(res.Edges) == 0 {
		art = "No relations found: " + focusLabel(a.graphFocus) + "\n" + art
	}
	art = relationsFooterLines(res, art)
	art = colorizeRelationsArt(art, relationsNodeLabels(res), res.Edges, a.selectedGraphEdge(), a.graphFocus, graphColorsEnabled)
	a.relationsArt.SetTitle(fmt.Sprintf(" %s: %s ", graphTitle(a.graphMode), focusLabel(a.graphFocus)))
	a.relationsArt.SetText(art)
	a.renderRelationsFooter()
}

// graphTitle is the page box title for a graph mode.
func graphTitle(mode string) string {
	if mode == "full" {
		return "Relations (full)"
	}
	return "Relations"
}

// selectedGraphEdge returns the currently selected adjacent edge, or the
// zero Relation when the focus has no edges.
func (a *app) selectedGraphEdge() providers.Relation {
	if len(a.graphEdges) == 0 {
		return providers.Relation{}
	}
	return a.graphEdges[a.graphEdgeIdx]
}

// buildRelationsPage wires the full-screen page widgets once. The box
// title already carries the kind, name and mode, so no extra header row.
func (a *app) buildRelationsPage() {
	a.relationsArt = tview.NewTextView().SetDynamicColors(true).SetWrap(false).SetScrollable(true)
	a.relationsArt.SetBorder(true)
	a.relationsArt.SetTitleColor(theme.titleColor())
	a.relationsArt.SetInputCapture(a.relationsGraphKeys)
	a.relationsFooter = tview.NewTextView().SetDynamicColors(true)
	a.relationsFooter.SetTextAlign(tview.AlignCenter)
	page := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(a.relationsArt, 0, 1, true).
		AddItem(a.relationsFooter, 3, 0, false)
	a.relationsPageView = page
}

func (a *app) relationsPage() tview.Primitive {
	return a.relationsPageView
}

// fullGraphDepth is where the full-graph walk stops when nothing else
// does first; the node budget usually beats it on hub-heavy graphs.
const fullGraphDepth = 4

// relationsFooterLines appends the honest-gap lines under the art:
// missing kinds first, truncation after, matching the page footer order.
func relationsFooterLines(res providers.RelationsResult, art string) string {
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
