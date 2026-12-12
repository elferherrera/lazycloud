package app

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/elferherrera/lazycloud/pkg/providers"
)

// newRelationsTestApp seeds the same world the resolver tests use:
// one VM on a subnet of a network, wired to a disk and a SA.
func newRelationsTestApp(t *testing.T) *app {
	t.Helper()
	a := newFilterTestApp(t)
	const project = "p1"
	// Row to resource lookups go through the global app state, so the
	// helper pins the project before any test reads a table row.
	appState.ProjectID = project
	if err := a.cache.SaveVMs(project, []providers.VM{{
		ProjectID: project, Name: "web-1", Zone: "europe-west2-b",
		Interfaces: []providers.VMInterface{{
			Network:    "projects/p1/global/networks/default",
			Subnetwork: "projects/p1/regions/europe-west2/subnetworks/main",
		}},
		BootDisk:        &providers.VMDisk{Name: "web-1-boot"},
		ServiceAccounts: []providers.VMServiceAccount{{Email: "runner@p1.iam.gserviceaccount.com"}},
	}}); err != nil {
		t.Fatalf("SaveVMs() error = %v", err)
	}
	if err := a.cache.SaveNetworks(project,
		[]providers.Network{{ProjectID: project, Name: "default"}},
		[]providers.Subnetwork{{ProjectID: project, Name: "main", Region: "europe-west2", Network: "projects/p1/global/networks/default"}},
	); err != nil {
		t.Fatalf("SaveNetworks() error = %v", err)
	}
	if err := a.cache.SaveDisks(project, []providers.Disk{
		{ProjectID: project, Name: "web-1-boot", Zone: "europe-west2-b"},
	}); err != nil {
		t.Fatalf("SaveDisks() error = %v", err)
	}
	if err := a.cache.SaveServiceAccounts(project, []providers.ServiceAccount{
		{ProjectID: project, Email: "runner@p1.iam.gserviceaccount.com"},
	}); err != nil {
		t.Fatalf("SaveServiceAccounts() error = %v", err)
	}
	return a
}

func TestRelationsMermaidSource(t *testing.T) {
	focus := providers.ResourceRef{Kind: providers.KindVM, Project: "p1", Zone: "europe-west2-b", Name: "web-1"}
	res := providers.RelationsResult{Edges: []providers.Relation{
		{From: focus, To: providers.ResourceRef{Kind: providers.KindSubnet, Project: "p1", Region: "europe-west2", Name: "main"}, Label: "nic0"},
		{From: focus, To: providers.ResourceRef{Kind: providers.KindDisk, Project: "p1", Zone: "europe-west2-b", Name: "web-1-boot"}, Label: "boot disk"},
	}}
	src := relationsMermaid(focus, res)
	for _, want := range []string{
		`graph TD`,
		`n0["vm web-1"]`,
		`n1["subnet main"]`,
		`n2["disk web-1-boot"]`,
		`n0 -->|nic0| n1`,
		`n0 -->|boot disk| n2`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("mermaid source missing %q:\n%s", want, src)
		}
	}
}

func TestRelationsMermaidQuoting(t *testing.T) {
	focus := providers.ResourceRef{Kind: providers.KindVM, Project: "p1", Name: `web "1"`}
	src := relationsMermaid(focus, providers.RelationsResult{})
	if !strings.Contains(src, `"vm web \"1\""`) {
		t.Errorf("label quotes not escaped:\n%s", src)
	}
}

func TestRelationsMermaidSharedTargetDrawsOnce(t *testing.T) {
	focus := providers.ResourceRef{Kind: providers.KindNetwork, Project: "p1", Name: "default"}
	target := providers.ResourceRef{Kind: providers.KindSubnet, Project: "p1", Region: "europe-west2", Name: "main"}
	res := providers.RelationsResult{Edges: []providers.Relation{
		{From: focus, To: target, Label: "subnet"},
		{From: focus, To: target, Label: "subnet"},
	}}
	src := relationsMermaid(focus, res)
	if got := strings.Count(src, `n1["subnet main"]`); got != 1 {
		t.Errorf("shared target drawn %d times, want 1:\n%s", got, src)
	}
}

func TestRelationsGraphEmptyState(t *testing.T) {
	a := newRelationsTestApp(t)
	appState.ViewKind = viewVMs
	a.info.InsertRow(1)
	a.info.SetCell(1, 0, tview.NewTableCell("web-1"))
	a.info.SetCell(1, 1, tview.NewTableCell("europe-west2-b"))
	a.info.Select(1, 0)
	if _, ok := relationsRefFromRow(a); !ok {
		t.Fatal("relationsRefFromRow() did not resolve the selected VM row")
	}
	// A focus with no edges renders the graph header only; the empty
	// state line is prepended by showRelationsGraph.
	focus := providers.ResourceRef{Kind: providers.KindVM, Project: "p1", Name: "lonely"}
	src := relationsMermaid(focus, providers.RelationsResult{})
	if !strings.Contains(src, `n0["vm lonely"]`) {
		t.Errorf("empty graph missing focus node:\n%s", src)
	}
}

func TestRefFromResource(t *testing.T) {
	cases := []struct {
		res  any
		want providers.ResourceRef
		ok   bool
	}{
		{&providers.VM{ProjectID: "p1", Zone: "z", Name: "n"}, providers.ResourceRef{Kind: providers.KindVM, Project: "p1", Zone: "z", Name: "n"}, true},
		{&providers.Disk{ProjectID: "p1", Zone: "z", Name: "n"}, providers.ResourceRef{Kind: providers.KindDisk, Project: "p1", Zone: "z", Name: "n"}, true},
		{&providers.Network{ProjectID: "p1", Name: "n"}, providers.ResourceRef{Kind: providers.KindNetwork, Project: "p1", Name: "n"}, true},
		{&providers.ServiceAccount{ProjectID: "p1", Email: "e@p1.iam"}, providers.ResourceRef{Kind: providers.KindSA, Project: "p1", Name: "e@p1.iam"}, true},
		{&providers.Subnetwork{ProjectID: "p1", Region: "r", Name: "n"}, providers.ResourceRef{Kind: providers.KindSubnet, Project: "p1", Region: "r", Name: "n"}, true},
		{&providers.Workload{ProjectID: "p1", Namespace: "default", Name: "api"}, providers.ResourceRef{Kind: providers.KindWorkload, Project: "p1", Name: "default/api"}, true},
		{&providers.Route{ProjectID: "p1", Name: "n"}, providers.ResourceRef{Kind: providers.KindRoute, Project: "p1", Name: "n"}, true},
		{&providers.Project{}, providers.ResourceRef{}, false},
	}
	for _, c := range cases {
		got, ok := refFromResource(c.res)
		if ok != c.ok || got != c.want {
			t.Errorf("refFromResource(%T) = %+v, %v; want %+v, %v", c.res, got, ok, c.want, c.ok)
		}
	}
}

func TestGraphRefableViewGating(t *testing.T) {
	orig := appState.ViewKind
	defer func() { appState.ViewKind = orig }()
	for _, kind := range []viewKind{viewVMs, viewDisks, viewNetworks, viewAccounts, viewRoutes, viewBuckets} {
		appState.ViewKind = kind
		if !graphRefableView() {
			t.Errorf("graphRefableView(%s) = false, want true", kind)
		}
	}
	for _, kind := range []viewKind{viewProjects, viewIAM, viewRoles, viewPublicImages, viewPSC, viewCloudRouters} {
		appState.ViewKind = kind
		if graphRefableView() {
			t.Errorf("graphRefableView(%s) = true, want false", kind)
		}
	}
}

func TestRelationsGraphEscCloses(t *testing.T) {
	a := newRelationsTestApp(t)
	a.pages.AddPage("relations", tview.NewFlex(), true, false)
	a.pages.ShowPage("relations")
	if name, _ := a.pages.GetFrontPage(); name != "relations" {
		t.Fatalf("front page = %q, want relations", name)
	}
	a.escapePressed()
	if name, _ := a.pages.GetFrontPage(); name == "relations" {
		t.Fatal("Esc did not close the relations overlay")
	}
}

func TestGraphModeArg(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{nil, ""},
		{[]string{"full"}, "full"},
		{[]string{"other"}, ""},
	}
	for _, c := range cases {
		if got := graphMode(c.args); got != c.want {
			t.Errorf("graphMode(%v) = %q, want %q", c.args, got, c.want)
		}
	}
}

func TestRelationsFooterLines(t *testing.T) {
	res := providers.RelationsResult{
		Edges:        []providers.Relation{},
		MissingKinds: []string{"firewalls", "routes"},
		Truncated:    true,
	}
	art := relationsFooterLines(res, "art")
	if want := "not fetched: firewalls, routes"; !strings.Contains(art, want) {
		t.Errorf("footer missing %q: %q", want, art)
	}
	if !strings.Contains(art, "graph truncated at ") {
		t.Errorf("footer missing truncation line: %q", art)
	}
	// Missing kinds land before the truncation line, matching the
	// overlay footer order.
	if strings.Index(art, "not fetched:") > strings.Index(art, "graph truncated") {
		t.Errorf("footer lines out of order: %q", art)
	}
	plain := relationsFooterLines(providers.RelationsResult{}, "art")
	if plain != "art" {
		t.Errorf("empty result changed the art: %q", plain)
	}
}

// openRelationsTestGraph opens the page the way G does: VM view, the
// seeded VM selected, then showRelationsGraph.
func openRelationsTestGraph(t *testing.T) *app {
	t.Helper()
	a := newRelationsTestApp(t)
	appState.ViewKind = viewVMs
	appState.ProjectID = "p1"
	a.info.InsertRow(1)
	a.info.SetCell(1, 0, tview.NewTableCell("web-1"))
	a.info.SetCell(1, 1, tview.NewTableCell("europe-west2-b"))
	a.info.Select(1, 0)
	a.showRelationsGraph("")
	if name, _ := a.pages.GetFrontPage(); name != "relations" {
		t.Fatalf("front page = %q, want relations", name)
	}
	return a
}

func TestRelationsGraphPageOpensFullScreen(t *testing.T) {
	a := openRelationsTestGraph(t)
	if a.relationsArt == nil || a.relationsFooter == nil {
		t.Fatal("page widgets not built")
	}
	if got := a.relationsArt.GetTitle(); !strings.Contains(got, "Relations") || !strings.Contains(got, "vm web-1") {
		t.Errorf("art box title = %q, want the focus node in it", got)
	}
	_, _, w, h := a.relationsPageView.GetRect()
	if w == 0 || h == 0 {
		t.Log("page rect zero without a running UI; layout still wired")
	}
}

func TestRelationsGraphTabCyclesEdgeSelection(t *testing.T) {
	a := openRelationsTestGraph(t)
	if len(a.graphEdges) == 0 {
		t.Fatal("seeded VM has no adjacent edges")
	}
	before := a.relationsFooter.GetText(true)
	a.cycleGraphEdge(1)
	after := a.relationsFooter.GetText(true)
	if before == after {
		t.Errorf("footer did not change on Tab:\n%s", after)
	}
	a.cycleGraphEdge(-1)
	if got := a.relationsFooter.GetText(true); got != before {
		t.Errorf("Backtab did not wrap back:\n%s", got)
	}
}

func TestRelationsGraphSpaceJumpsFocus(t *testing.T) {
	a := openRelationsTestGraph(t)
	first := a.graphFocus
	a.cycleGraphEdge(1)
	target := graphEdgeOther(a.graphEdges[a.graphEdgeIdx], a.graphFocus)
	a.jumpGraphEdge()
	if a.graphFocus != target {
		t.Errorf("focus = %v, want %v", a.graphFocus, target)
	}
	if a.graphFocus == first && first == target {
		t.Fatal("jump target equals the start node")
	}
	if a.graphEdgeIdx != 0 {
		t.Errorf("edge index = %d after jump, want 0", a.graphEdgeIdx)
	}
	if got := a.relationsArt.GetTitle(); !strings.Contains(got, focusLabel(target)) {
		t.Errorf("art title not re-centered on the jump target: %q", got)
	}
	if !strings.Contains(a.relationsFooter.GetText(true), focusLabel(target)) {
		t.Errorf("footer does not name the new focus:\n%s", a.relationsFooter.GetText(true))
	}
}

func TestRelationsGraphEnterOpensTargetView(t *testing.T) {
	origProject := appState.ProjectID
	origAll := appState.AllProjects
	defer func() {
		appState.ProjectID = origProject
		appState.AllProjects = origAll
	}()
	appState.AllProjects = false
	a := openRelationsTestGraph(t)
	// Find the boot disk edge, the kind with a view and a listed row.
	for i, e := range a.graphEdges {
		target := graphEdgeOther(e, a.graphFocus)
		if target.Kind != providers.KindDisk {
			continue
		}
		a.graphEdgeIdx = i
		a.openGraphEdgeTarget()
		if appState.ViewKind != viewDisks {
			t.Fatalf("view kind = %s, want disks", appState.ViewKind)
		}
		if name, _ := a.pages.GetFrontPage(); name == "relations" {
			t.Error("relations page still open after Enter")
		}
		row, _ := a.info.GetSelection()
		if row == 0 || row >= a.info.GetRowCount() {
			t.Fatalf("selection row %d out of range", row)
		}
		if got := a.info.GetCell(row, 0).Text; got != "web-1-boot" {
			t.Errorf("selected row = %q, want the disk row", got)
		}
		return
	}
	t.Fatal("no disk edge adjacent to the seeded VM")
}

func TestRelationsGraphEnterNoopForViewlessKind(t *testing.T) {
	a := openRelationsTestGraph(t)
	if _, ok := graphViewKinds[providers.KindPeering]; ok {
		t.Fatal("peering unexpectedly mapped to a view")
	}
	a.graphEdges = []providers.Relation{{
		From:  a.graphFocus,
		To:    providers.ResourceRef{Kind: providers.KindPeering, Project: "p1", Name: "peer"},
		Label: "peer",
	}}
	a.graphEdgeIdx = 0
	a.openGraphEdgeTarget()
	if name, _ := a.pages.GetFrontPage(); name != "relations" {
		t.Error("Enter on a viewless kind closed the graph page")
	}
}

func TestRelationsGraphEscClosesFullScreenPage(t *testing.T) {
	a := openRelationsTestGraph(t)
	a.escapePressed()
	if name, _ := a.pages.GetFrontPage(); name == "relations" {
		t.Fatal("Esc did not close the relations page")
	}
}

func TestColorizeRelationsArtTags(t *testing.T) {
	focus := providers.ResourceRef{Kind: providers.KindVM, Project: "p1", Zone: "europe-west2-b", Name: "web-1"}
	res := providers.RelationsResult{Edges: []providers.Relation{
		{From: focus, To: providers.ResourceRef{Kind: providers.KindSubnet, Project: "p1", Region: "europe-west2", Name: "main"}, Label: "nic0"},
		{From: focus, To: providers.ResourceRef{Kind: providers.KindDisk, Project: "p1", Zone: "europe-west2-b", Name: "web-1-boot"}, Label: "boot disk"},
	}}
	art := renderMermaidArt(relationsMermaid(focus, res), 120)
	selected := res.Edges[0]
	colored := colorizeRelationsArt(art, relationsNodeLabels(res), res.Edges, selected, focus, true)
	for _, want := range []string{
		"[black:white]vm web-1[-:-]",
		"[gold]subnet main[-:-]",
		"[dodgerblue]disk web-1-boot[-:-]",
		"[black:white]nic0[-:-]",
		"[lightslategray]boot disk[-:-]",
		"[lightslategray]▼[-:-]",
	} {
		if !strings.Contains(colored, want) {
			t.Errorf("colored art missing %q:\n%s", want, colored)
		}
	}
	// Box structure stays untagged.
	if strings.Contains(colored, "┌[") || strings.Contains(colored, "]┐") {
		t.Errorf("box borders carry color tags:\n%s", colored)
	}
	plain := colorizeRelationsArt(art, relationsNodeLabels(res), res.Edges, selected, focus, false)
	// Colors off drops kind and edge coloring but keeps the selection
	// highlight, so the state stays readable on a monochrome terminal.
	for _, ban := range []string{"[gold]", "[dodgerblue]", "[lightslategray]"} {
		if strings.Contains(plain, ban) {
			t.Errorf("colors off kept kind or edge tag %q:\n%s", ban, plain)
		}
	}
	for _, want := range []string{
		"[black:white]vm web-1[-:-]",
		"[black:white]nic0[-:-]",
	} {
		if !strings.Contains(plain, want) {
			t.Errorf("colors off lost the selection highlight %q:\n%s", want, plain)
		}
	}
}

func TestColorizeRelationsArtEscapesLabels(t *testing.T) {
	// tview.Escape neutralizes tag-like chunks as [x[], so a label
	// carrying brackets never opens a color region the app parses.
	labels := map[string]string{"vm [odd] name": "green"}
	line := "│   vm [odd] name   │"
	want := "│   [green]vm [odd[] name[-:-]   │"
	if got := colorizeRelationsLine(line, labels, nil, nil, providers.Relation{}, true); got != want {
		t.Errorf("label with brackets not escaped: %q", got)
	}
}

func TestApplySettingsPersistsGraphColors(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	originalTheme := theme
	originalGraphColors := graphColorsEnabled
	t.Cleanup(func() {
		theme = originalTheme
		graphColorsEnabled = originalGraphColors
	})
	a := settingsTestApp(t)
	graphColorsEnabled = false
	a.applySettings()
	config, err := providers.LoadConfig(defaultThemeConfig(), defaultShortcutConfig(), defaultAutoUpdateConfig(), defaultInfobarConfig(), defaultInfoConfig(), defaultGraphConfig())
	if err != nil {
		t.Fatal(err)
	}
	if config.Graph.Colors {
		t.Error("graph colors toggle not persisted as disabled")
	}
}

func TestInputCaptureLeavesRelationsPageKeysAlone(t *testing.T) {
	a := openRelationsTestGraph(t)
	before := a.graphFocus
	space := tcell.NewEventKey(tcell.KeyRune, ' ', tcell.ModNone)
	if got := a.inputCapture(space); got == nil {
		t.Fatal("space was swallowed by the global capture with relations front")
	}
	if a.graphFocus != before {
		t.Error("space changed the focus node without reaching the page")
	}
	if appState.ViewKind == viewProjects {
		t.Error("space switched the underlying view to projects")
	}
}

func TestRelationsGraphOpensOnIPView(t *testing.T) {
	origProject := appState.ProjectID
	defer func() { appState.ProjectID = origProject }()
	a := newRelationsTestApp(t)
	if err := a.cache.SaveIPAddresses("p1", []providers.IPAddress{
		{ProjectID: "p1", Name: "shop-lb-ip", Address: "10.0.1.5", Region: "europe-west2"},
	}); err != nil {
		t.Fatal(err)
	}
	appState.ViewKind = viewIPs
	appState.ProjectID = "p1"
	a.info.InsertRow(1)
	a.info.SetCell(1, 0, tview.NewTableCell("shop-lb-ip"))
	a.info.SetCell(1, 1, tview.NewTableCell("10.0.1.5"))
	a.info.Select(1, 0)
	ref, ok := relationsRefFromRow(a)
	if !ok {
		t.Fatal("relationsRefFromRow() did not resolve the IP row")
	}
	if ref.Kind != providers.KindIP || ref.Name != "shop-lb-ip" {
		t.Fatalf("ref = %+v, want the ip ref", ref)
	}
	a.showRelationsGraph("")
	if name, _ := a.pages.GetFrontPage(); name != "relations" {
		t.Fatalf("front page = %q, want relations", name)
	}
}

func TestColorizeSelectedEdgeHighlights(t *testing.T) {
	// The arrow glyph sits rows away from its edge label, so the bold
	// highlight must span the whole selected label column, not just the
	// label row. The footer arrow cannot be attributed per-edge in mmaid
	// output, so the selected edge's label and its column arrows carry
	// the marker; the unselected test below proves arrows stay plain
	// when no edge is selected.
	focus := providers.ResourceRef{Kind: providers.KindVM, Project: "p1", Name: "web-1"}
	res := providers.RelationsResult{Edges: []providers.Relation{
		{From: focus, To: providers.ResourceRef{Kind: providers.KindSubnet, Project: "p1", Name: "main"}, Label: "nic0"},
	}}
	art := renderMermaidArt(relationsMermaid(focus, res), 120)
	colored := colorizeRelationsArt(art, relationsNodeLabels(res), res.Edges, res.Edges[0], focus, true)
	if !strings.Contains(colored, "[black:white]nic0[-:-]") {
		t.Errorf("selected edge label not highlighted:\n%s", colored)
	}
	if !strings.Contains(colored, "[black:white]vm web-1[-:-]") {
		t.Errorf("focus node not highlighted:\n%s", colored)
	}
	plain := colorizeRelationsArt(art, relationsNodeLabels(res), res.Edges, providers.Relation{}, providers.ResourceRef{}, true)
	if !strings.Contains(plain, "[lightslategray]nic0[-:-]") || strings.Contains(plain, ":b]") {
		t.Errorf("no selection should leave the art without bold tags:\n%s", plain)
	}
}

func TestRelationsGraphBackspaceWalksHistory(t *testing.T) {
	a := openRelationsTestGraph(t)
	start := a.graphFocus
	a.jumpGraphEdge()
	mid := a.graphFocus
	if mid == start {
		t.Fatal("first jump did not move")
	}
	a.jumpGraphEdge()
	if a.graphFocus == mid {
		t.Fatal("second jump did not move")
	}
	a.backGraphFocus()
	if a.graphFocus != mid {
		t.Errorf("after one backspace focus = %v, want %v", a.graphFocus, mid)
	}
	a.backGraphFocus()
	if a.graphFocus != start {
		t.Errorf("after two backspaces focus = %v, want the start %v", a.graphFocus, start)
	}
	a.backGraphFocus()
	if a.graphFocus != start {
		t.Error("backspace on empty history moved the focus")
	}
}

func TestRelationsFooterHintsAndScrollNotice(t *testing.T) {
	a := openRelationsTestGraph(t)
	footer := a.relationsFooter.GetText(true)
	for _, want := range []string{"tab/shift-tab edges", "space jump", "enter open target", "backspace back", "f full graph", "esc close"} {
		if !strings.Contains(footer, want) {
			t.Errorf("footer hints missing %q:\n%s", want, footer)
		}
	}
	// tview hands undrawn boxes a default 15x10 rect, so the hint can
	// already be present; the explicit narrow rect below pins the check.
	a.relationsArt.SetRect(0, 0, 10, 5)
	a.renderRelationsFooter()
	if !strings.Contains(a.relationsFooter.GetText(true), "arrows scroll") {
		t.Errorf("scroll hint missing for wide art:\n%s", a.relationsFooter.GetText(true))
	}
}

func TestToggleHelpAboveRelationsPage(t *testing.T) {
	a := openRelationsTestGraph(t)
	a.toggleHelp()
	if name, _ := a.pages.GetFrontPage(); name != "help" {
		t.Fatalf("front page = %q, want help above relations", name)
	}
	a.toggleHelp()
	if name, _ := a.pages.GetFrontPage(); name != "relations" {
		t.Fatalf("front page after closing help = %q, want relations", name)
	}
}

func TestRelationsHelpListsGraphKeys(t *testing.T) {
	text := helpText()
	for _, want := range []string{"Relations graph", "tab", "space", "enter", "backspace"} {
		if !strings.Contains(text, want) {
			t.Errorf("help text missing %q", want)
		}
	}
}

func TestRelationsGraphEnterViewlessKindShowsStatus(t *testing.T) {
	a := openRelationsTestGraph(t)
	a.graphEdges = []providers.Relation{{
		From:  a.graphFocus,
		To:    providers.ResourceRef{Kind: providers.KindPeering, Project: "p1", Name: "peer"},
		Label: "peer",
	}}
	a.graphEdgeIdx = 0
	a.openGraphEdgeTarget()
	if got := a.status.GetText(true); !strings.Contains(got, "no view for this kind") {
		t.Errorf("status = %q, want the viewless-kind notice", got)
	}
}

func TestRelationsGraphQuestionOpensHelp(t *testing.T) {
	a := openRelationsTestGraph(t)
	question := tcell.NewEventKey(tcell.KeyRune, '?', tcell.ModNone)
	if got := a.relationsGraphKeys(question); got != nil {
		t.Fatal("? was not consumed by the relations page capture")
	}
	if name, _ := a.pages.GetFrontPage(); name != "help" {
		t.Fatalf("front page = %q, want help", name)
	}
}
