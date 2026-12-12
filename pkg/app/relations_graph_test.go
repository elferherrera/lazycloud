package app

import (
	"strings"
	"testing"

	"github.com/rivo/tview"

	"github.com/elferherrera/lazycloud/pkg/providers"
)

// newRelationsTestApp seeds the same world the resolver tests use:
// one VM on a subnet of a network, wired to a disk and a SA.
func newRelationsTestApp(t *testing.T) *app {
	t.Helper()
	a := newFilterTestApp(t)
	const project = "p1"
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
	art := relationsFooter(res, "art")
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
	plain := relationsFooter(providers.RelationsResult{}, "art")
	if plain != "art" {
		t.Errorf("empty result changed the art: %q", plain)
	}
}
