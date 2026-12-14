package app

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"sort"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"

	"github.com/elferherrera/lazycloud/pkg/providers"
)

type shortcut struct {
	key        rune
	specialKey tcell.Key
	desc       string
	visible    func() bool
	enabled    func(a *app) bool
	run        func(a *app)
	commands   []viewCommand
}

type viewCommand struct {
	cmd  string
	desc string
	view viewKind
}

func inProjectsView() bool {
	return appState.ViewKind == viewProjects
}

func inVMView() bool {
	return appState.ViewKind == viewVMs || appState.ViewKind == viewVMsAll
}

func inClustersView() bool {
	return appState.ViewKind == viewClusters || appState.ViewKind == viewClustersAll
}

func inNodePoolsView() bool {
	return appState.ViewKind == viewNodePools
}

func inDNSZonesView() bool {
	return appState.ViewKind == viewDNSZones || appState.ViewKind == viewDNSZonesAll
}

func inInstanceGroupsView() bool {
	return appState.ViewKind == viewInstanceGroups || appState.ViewKind == viewInstanceGroupsAll
}

func inInstanceTemplatesView() bool {
	return appState.ViewKind == viewInstanceTemplates || appState.ViewKind == viewInstanceTemplatesAll
}

func inBucketsView() bool {
	return appState.ViewKind == viewBuckets || appState.ViewKind == viewBucketsAll
}

func inRoutesView() bool {
	return appState.ViewKind == viewRoutes || appState.ViewKind == viewRoutesAll
}

func inLogsView() bool {
	return inVMView() || inClustersView() || inNodePoolsView() || appState.ViewKind == viewWorkloads
}

// The shortcuts table is the single source of truth for key bindings: the
// global input capture dispatches on it and the help overlay renders it.
// Shortcuts with a visible predicate are rendered only when it holds.
// It is populated in init rather than as a var initializer because the
// definitions reference app methods (setView) that read this slice, which
// would otherwise form an initialization cycle.
var shortcuts []shortcut

func init() {
	shortcuts = []shortcut{
		{key: ':', desc: "focus command", run: (*app).focusCmd, commands: []viewCommand{
			{":projects", "show projects", viewProjects},
			{":ips", "show IP addresses", viewIPs},
			{":networks", "show VPCs and subnets", viewNetworks},
			{":accounts", "show service accounts", viewAccounts},
			{":vms", "show VMs", viewVMs},
			{":buckets", "show buckets", viewBuckets},
			{":lbs", "show load balancers", viewLBs},
			{":clusters", "show kubernetes clusters", viewClusters},
			{":routes", "show routes", viewRoutes},
			{":firewalls", "show firewall rules", viewFirewalls},
			{":dns", "show DNS zones", viewDNSZones},
			{":routers", "show cloud routers", viewCloudRouters},
			{":vpns", "show VPN gateways", viewVPNs},
			{":igs", "show instance groups", viewInstanceGroups},
			{":reservations", "show reservations", viewReservations},
			{":images", "show images", viewImages},
			{":public-images", "show public images", viewPublicImages},
			{":templates", "show instance templates", viewInstanceTemplates},
			{":disks", "show disks", viewDisks},
			{":snapshots", "show disk snapshots", viewSnapshots},
			{":iam", "show iam policy", viewIAM},
			{":roles", "show custom roles", viewRoles},
			{":search", "open the search side panel", ""},
		}},
		{key: '/', desc: "filter list ('- x' excludes, Tab details)", run: (*app).startFilter},
		{key: 'a', desc: "toggle all projects", run: (*app).toggleAllProjects},
		{
			specialKey: tcell.KeyCtrlF,
			desc:       "search side panel (Tab toggle, Esc close)",
			run:        (*app).openSearch,
		},
		{key: ' ', desc: "show projects", run: func(a *app) {
			a.setView(viewProjects)
			a.startFilter()
		}},
		{key: '1', desc: "show projects", run: func(a *app) { a.setView(viewProjects) }},
		{key: '2', desc: "show VMs", run: func(a *app) { showVMs(a) }},
		{key: '3', desc: "show buckets", run: func(a *app) { showBuckets(a) }},
		{key: '4', desc: "show service accounts", run: func(a *app) { showAccounts(a) }},
		{key: '5', desc: "show IP addresses", run: (*app).showIPs},
		{key: '6', desc: "show VPCs and subnets", run: (*app).showNetworks},
		{key: '7', desc: "show load balancers", run: showLBs},
		{key: '8', desc: "show kubernetes clusters", run: showClusters},
		{key: '9', desc: "show routes", run: showRoutes},
		{key: '0', desc: "show firewall rules", run: showFirewalls},
		{
			key:     'w',
			desc:    "show workloads for cluster",
			visible: inClustersView,
			enabled: func(a *app) bool { return inClustersView() },
			run:     (*app).showClusterWorkloads,
		},
		{
			key:     'n',
			desc:    "show node pools for cluster",
			visible: inClustersView,
			enabled: func(a *app) bool { return inClustersView() },
			run:     (*app).showClusterNodePools,
		},
		{
			key:     'm',
			desc:    "show VMs for node pool",
			visible: inNodePoolsView,
			enabled: func(a *app) bool { return inNodePoolsView() },
			run:     (*app).showNodePoolVMs,
		},
		{
			key:     'm',
			desc:    "show VMs for instance group",
			visible: inInstanceGroupsView,
			enabled: func(a *app) bool { return inInstanceGroupsView() },
			run:     (*app).showInstanceGroupVMs,
		},
		{
			key:     'm',
			desc:    "show VMs for instance template",
			visible: inInstanceTemplatesView,
			enabled: func(a *app) bool { return inInstanceTemplatesView() },
			run:     (*app).showTemplateVMs,
		},
		{
			key:     'i',
			desc:    "show iam policy for bucket",
			visible: inBucketsView,
			enabled: func(a *app) bool { return inBucketsView() },
			run:     (*app).showBucketIAM,
		},
		{
			key:     'i',
			desc:    "open k9s in a zellij floating window",
			visible: func() bool { return appState.ViewKind == viewWorkloads },
			enabled: func(a *app) bool { return appState.ViewKind == viewWorkloads },
			run:     (*app).openWorkloadK9s,
		},
		{
			key:     'd',
			desc:    "show dns records for zone",
			visible: inDNSZonesView,
			enabled: func(a *app) bool { return inDNSZonesView() },
			run:     (*app).showZoneDNSRecords,
		},
		{
			key:     'd',
			desc:    "open log file in editor",
			visible: func() bool { return !inDNSZonesView() },
			enabled: func(a *app) bool { return !inDNSZonesView() },
			run:     (*app).openLogFile,
		},
		{
			specialKey: tcell.KeyF1,
			desc:       "open settings",
			run:        (*app).openSettings,
		},
		{
			key:     'b',
			desc:    "back to previous view",
			enabled: func(a *app) bool { return appState.PrevViewKind != "" },
			run:     func(a *app) { a.setView(appState.PrevViewKind) },
		},
		{
			key:     'e',
			desc:    "open cluster autoscaler logs in GCP console",
			visible: inClustersView,
			enabled: func(a *app) bool { return inClustersView() },
			run:     (*app).openClusterAutoscalerLogs,
		},
		{
			key:     'f',
			desc:    "open cluster create audit logs in GCP console",
			visible: inClustersView,
			enabled: func(a *app) bool { return inClustersView() },
			run:     (*app).openClusterCreateAuditLogs,
		},
		{
			key:     'e',
			desc:    "open workload events in GCP console",
			visible: func() bool { return appState.ViewKind == viewWorkloads },
			enabled: func(a *app) bool { return appState.ViewKind == viewWorkloads },
			run:     (*app).openWorkloadEvents,
		},
		{
			key:     'c',
			desc:    "fetch cluster credentials",
			visible: inClustersView,
			enabled: func(a *app) bool { return inClustersView() },
			run:     (*app).getClusterCredentials,
		},
		{
			key:     'c',
			desc:    "show next hop chart for route",
			visible: inRoutesView,
			enabled: func(a *app) bool { return inRoutesView() },
			run:     (*app).showRouteHopChart,
		},
		{
			key:     'c',
			desc:    "open shell with kubectl context set",
			visible: func() bool { return appState.ViewKind == viewWorkloads },
			enabled: func(a *app) bool { return appState.ViewKind == viewWorkloads },
			run:     (*app).openWorkloadShell,
		},
		{
			key:     'r',
			desc:    "restore last deleted project",
			visible: inProjectsView,
			enabled: func(a *app) bool { return inProjectsView() },
			run:     (*app).restoreProject,
		},
		{
			key:     'x',
			desc:    "delete project from cache",
			visible: inProjectsView,
			enabled: func(a *app) bool { return inProjectsView() },
			run:     (*app).deleteProject,
		},
		{key: 'u', desc: "update cache", run: (*app).refreshView},
		{key: 'U', desc: "update cache for all views", run: (*app).refreshProjectViews},
		// Capital C is free (lowercase c belongs to cluster actions); it
		// opens the picker, so the help overlay and the infobar pick the
		// binding up from this table automatically.
		{key: 'C', desc: "switch cloud", run: (*app).openCloudPicker},
		{key: 'y', desc: "copy row to clipboard", run: (*app).copyRow},
		{key: 'v', desc: "show row details", run: (*app).showRowDetails},
		{key: 'g', desc: "open in cloud console", run: (*app).openConsole},
		{
			key:     'G',
			desc:    "relations graph",
			visible: graphRefableView,
			enabled: func(a *app) bool {
				return graphRefableView() && relationsGraphRowSelected(a)
			},
			run: func(a *app) { a.showRelationsGraph("") },
		},
		{
			// f doubles as the clusters-view audit-log key; elsewhere it is
			// free, and the dispatcher takes the first enabled entry.
			key:     'f',
			desc:    "full graph",
			visible: func() bool { return graphRefableView() && !inClustersView() },
			enabled: func(a *app) bool {
				return graphRefableView() && !inClustersView() && relationsGraphRowSelected(a)
			},
			run: func(a *app) { a.showRelationsGraph("full") },
		},
		{
			key:     'l',
			desc:    "open logs in GCP console",
			visible: inLogsView,
			enabled: func(a *app) bool { return inLogsView() },
			run:     (*app).openLogs,
		},
		{
			key:     's',
			desc:    "SSH to VM via IAP",
			visible: inVMView,
			enabled: func(a *app) bool { return inVMView() },
			run:     (*app).sshVM,
		},
		{key: '?', desc: "toggle help", run: (*app).toggleHelp},
		{
			key:  'q',
			desc: "quit",
			enabled: func(a *app) bool {
				return a.tapp.GetFocus() == a.info
			},
			run: (*app).quit,
		},
	}
}

func (a *app) inputCapture(event *tcell.EventKey) *tcell.EventKey {
	switch event.Key() {
	case tcell.KeyCtrlC:
		a.quit()
		return nil
	case tcell.KeyEsc:
		a.escapePressed()
		return nil
	case tcell.KeyTab, tcell.KeyBacktab:
		// While the search panel is open, Tab cycles focus through its
		// query input, its results table and the main view, Backtab
		// backwards; the panel stays open the whole way. Filter-mode Tab
		// keeps its older job of cycling detail paths while the bottom
		// filter input itself is focused, since that is where the user
		// is typing.
		if a.searchOpen.Load() {
			focus := a.tapp.GetFocus()
			backward := event.Key() == tcell.KeyBacktab
			if focus == a.searchInput || focus == a.searchResults || focus == a.info {
				a.cycleSearchFocus(backward)
				return nil
			}
			if appState.CmdMode != modeFilter {
				a.cycleSearchFocus(backward)
				return nil
			}
		}
		if appState.CmdMode == modeFilter && (a.tapp.GetFocus() == a.cmd || a.tapp.GetFocus() == a.info) {
			a.completeFilterDetail(event.Key() == tcell.KeyTab)
			return nil
		}
		if appState.CmdMode == modeCmd && a.tapp.GetFocus() == a.cmd {
			a.completeCommand(event.Key() == tcell.KeyTab)
			return nil
		}
	}
	// While the search panel has focus, runes are query text or results
	// navigation: only Esc (close) and Tab (focus toggle) act, both handled
	// above, so everything else reaches the panel widgets untouched.
	if a.searchOpen.Load() {
		focus := a.tapp.GetFocus()
		if focus == a.searchInput || focus == a.searchResults {
			return event
		}
	}
	// The settings form and the help text own their keys while focused:
	// space toggles checkboxes and arrows scroll instead of firing the
	// matching global shortcuts. Focus lands on the form's items (the
	// checkboxes, buttons), so the page membership decides, and "?"
	// still closes the help overlay.
	focus := a.tapp.GetFocus()
	if focus == a.helpText {
		if event.Key() == tcell.KeyRune && event.Rune() == '?' {
			a.toggleHelp()
			return nil
		}
		return event
	}
	if page, _ := a.pages.GetFrontPage(); page == "settings" && a.settingsForm != nil {
		return event
	}
	// The pod picker list owns its keys while focused: arrows move the
	// selection and Enter opens the logs, instead of firing the matching
	// global shortcuts.
	if page, _ := a.pages.GetFrontPage(); page == "pods" {
		return event
	}
	// Same for the relations graph page: its capture handles tab, space
	// and enter, and arrows must reach the art view for scrolling, so no
	// global rune shortcut (space included) may fire under the page.
	if page, _ := a.pages.GetFrontPage(); page == "relations" {
		return event
	}
	// Same for the cloud picker: the list owns its keys while focused,
	// arrows and Enter drive the selection instead of firing the
	// global shortcuts.
	if page, _ := a.pages.GetFrontPage(); page == cloudPickerPage {
		return event
	}
	if a.tapp.GetFocus() == a.cmd {
		return event
	}
	for _, s := range shortcuts {
		if !s.matches(event) {
			continue
		}
		enabled := s.enabled
		if enabled == nil {
			enabled = func(a *app) bool { return true }
		}
		if !enabled(a) {
			continue
		}
		s.run(a)
		return nil
	}
	return event
}

func (a *app) focusCmd() {
	if appState.CmdMode == modeFilter {
		a.savedFilter = a.cmd.GetText()
		a.filterStashed = true
		a.statusText("")
	}
	appState.CmdMode = modeCmd
	a.cmd.SetText("")
	a.cmd.SetBorder(true)
	a.cmd.SetLabel(": ")
	a.tapp.SetFocus(a.cmd)
	a.refreshInfobar()
}

func (a *app) startFilter() {
	if a.filterStashed {
		a.restoreFilter()
	}
	if appState.CmdMode == modeFilter && a.tapp.GetFocus() == a.info {
		a.setFilterBase(a.visibleRows)
		a.cmd.SetText("")
	} else {
		if appState.CmdMode == modeFilter {
			a.exitFilterMode()
		}
		appState.CmdMode = modeFilter
		a.setFilterBase(a.allRows)
		a.cmd.SetBorder(true)
		a.cmd.SetLabel(" / ")
		a.cmd.SetText("")
	}
	a.enterFilterMode()
	a.tapp.SetFocus(a.cmd)
	a.refreshInfobar()
}

func (a *app) completeFilterDetail(forward bool) {
	paths := detailPaths(views[appState.ViewKind].samples)
	if len(paths) == 0 {
		return
	}
	text := a.cmd.GetText()
	head, rest, _ := strings.Cut(text, " ")
	rest = strings.TrimSpace(rest)
	idx := -1
	for i, p := range paths {
		if strings.EqualFold(head, p) {
			idx = i
			break
		}
	}
	if idx < 0 {
		idx = detailPathPrefixIndex(paths, head, forward)
		if idx < 0 {
			if forward {
				a.cmd.SetText(paths[0] + " " + text)
			} else {
				a.cmd.SetText(paths[len(paths)-1] + " " + text)
			}
			return
		}
		a.cmd.SetText(paths[idx] + " " + rest)
		return
	}
	if (forward && idx == len(paths)-1) || (!forward && idx == 0) {
		a.cmd.SetText(rest)
		return
	}
	if forward {
		a.cmd.SetText(paths[idx+1] + " " + rest)
	} else {
		a.cmd.SetText(paths[idx-1] + " " + rest)
	}
}

func detailPathPrefixIndex(paths []string, head string, forward bool) int {
	if forward {
		for i, p := range paths {
			if detailPathHasPrefix(p, head) {
				return i
			}
		}
		return -1
	}
	for i := len(paths) - 1; i >= 0; i-- {
		if detailPathHasPrefix(paths[i], head) {
			return i
		}
	}
	return -1
}

func detailPathHasPrefix(p, head string) bool {
	return len(head) <= len(p) && strings.EqualFold(p[:len(head)], head)
}

func commandNames() []string {
	seen := make(map[string]bool)
	names := make([]string, 0, len(viewCommands)+len(commands))
	for name := range viewCommands {
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	for name := range commands {
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func (a *app) completeCommand(forward bool) {
	candidates := commandNames()
	if len(candidates) == 0 {
		return
	}
	text := strings.TrimSpace(a.cmd.GetText())
	if strings.Contains(text, " ") {
		return
	}
	for i, c := range candidates {
		if !strings.EqualFold(c, text) {
			continue
		}
		switch {
		case forward && i == len(candidates)-1:
			a.cmd.SetText(candidates[0])
		case !forward && i == 0:
			a.cmd.SetText(candidates[len(candidates)-1])
		case forward:
			a.cmd.SetText(candidates[i+1])
		default:
			a.cmd.SetText(candidates[i-1])
		}
		return
	}
	matches := make([]string, 0, len(candidates))
	for _, c := range candidates {
		if strings.HasPrefix(strings.ToLower(c), strings.ToLower(text)) {
			matches = append(matches, c)
		}
	}
	if len(matches) == 0 {
		return
	}
	if forward {
		a.cmd.SetText(matches[0])
	} else {
		a.cmd.SetText(matches[len(matches)-1])
	}
}

func (a *app) toggleAllProjects() {
	appState.AllProjects = !appState.AllProjects
	renderSummary(a.summary)
	switch appState.ViewKind {
	case viewProjects, viewWorkloads, viewDNSRecords, viewNodePools, viewPublicImages:
	case viewIPs, viewIPsAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(ipsViewKind())
		}
	case viewNetworks, viewNetworksAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(networksViewKind())
		}
	case viewPeerings, viewPeeringsAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(peeringsViewKind())
		}
	case viewRoutes, viewRoutesAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(routesViewKind())
		}
	case viewFirewalls, viewFirewallsAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(firewallsViewKind())
		}
	case viewAccounts, viewAccountsAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(accountsViewKind())
		}
	case viewVMs, viewVMsAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(vmsViewKind())
		}
	case viewBuckets, viewBucketsAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(bucketsViewKind())
		}
	case viewLBs, viewLBsAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(lbsViewKind())
		}
	case viewClusters, viewClustersAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(clustersViewKind())
		}
	case viewDNSZones, viewDNSZonesAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(dnsZonesViewKind())
		}
	case viewCloudRouters, viewCloudRoutersAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(cloudRoutersViewKind())
		}
	case viewVPNs, viewVPNsAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(vpnsViewKind())
		}
	case viewPSC, viewPSCAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(pscViewKind())
		}
	case viewInstanceGroups, viewInstanceGroupsAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(instanceGroupsViewKind())
		}
	case viewReservations, viewReservationsAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(reservationsViewKind())
		}
	case viewImages, viewImagesAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(imagesViewKind())
		}
	case viewInstanceTemplates, viewInstanceTemplatesAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(instanceTemplatesViewKind())
		}
	case viewDisks, viewDisksAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(disksViewKind())
		}
	case viewSnapshots, viewSnapshotsAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(snapshotsViewKind())
		}
	case viewIAM, viewIAMAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(iamViewKind())
		}
	case viewRoles, viewRolesAll:
		if !appState.AllProjects && appState.ProjectID == "" {
			a.statusText("[red]No project selected[-]")
		} else {
			a.setView(rolesViewKind())
		}
	}
}

func (a *app) restoreProject() {
	p, err := a.cache.RestoreProject()
	if err != nil {
		a.statusText("[red]Failed to restore project: [-]" + err.Error())
		return
	}
	if p == nil {
		a.statusText("[red]No deleted projects to restore[-]")
		return
	}
	a.setView(viewProjects)
	a.statusText(fmt.Sprintf("[green]Restored %s[-]", p.ProjectID))
}

func (a *app) openLogs() {
	if inClustersView() {
		a.openClusterNodeEvents()
		return
	}
	if inNodePoolsView() {
		a.openNodePoolEvents()
		return
	}
	if appState.ViewKind == viewWorkloads {
		a.openWorkloadLogs()
		return
	}
	a.openVMLogging()
}

func (a *app) showIPs() {
	if !appState.AllProjects && appState.ProjectID == "" {
		a.statusText("[red]No project selected[-]")
		return
	}
	a.setView(ipsViewKind())
}

func (a *app) showNetworks() {
	if !appState.AllProjects && appState.ProjectID == "" {
		a.statusText("[red]No project selected[-]")
		return
	}
	a.setView(networksViewKind())
}

func (a *app) deleteProject() {
	row, _ := a.info.GetSelection()
	if row <= 0 || row >= a.info.GetRowCount() {
		return
	}
	p, err := a.cache.DeleteProject(a.info.GetCell(row, 0).Text)
	if err != nil {
		a.statusText("[red]Failed to delete project: [-]" + err.Error())
		return
	}
	if p == nil {
		a.statusText("[red]Project not found in cache[-]")
		return
	}
	if appState.ProjectID == p.ProjectID {
		appState.ProjectID = ""
		appState.Name = ""
		appState.ProjectNumber = ""
		renderSummary(a.summary)
	}
	a.markViewAutoFetched(viewProjects)
	a.setView(viewProjects)
	a.statusText(fmt.Sprintf("[green]Removed %s from cache[-]", p.ProjectID))
}

func (a *app) refreshView() {
	a.markViewAutoFetched(appState.ViewKind)
	views[appState.ViewKind].refresh(a)
}

// refreshProjectViews updates the cache of every per-project view for the
// current project, one after another, showing the view being fetched. With
// all-projects selected it walks every cached project instead.
func (a *app) refreshProjectViews() {
	if appState.AllProjects {
		a.refreshAllProjectsViews()
		return
	}
	if appState.ProjectID == "" {
		a.statusText("[red]No project selected[-]")
		return
	}
	projectID := appState.ProjectID
	a.statusProgress(fmt.Sprintf("Updating all views for %s...", projectID))
	for _, kind := range projectViewKinds {
		a.markAutoFetched(autoFetchKey(kind, projectID))
	}
	a.goBackground(func() {
		p := newProgress(len(projectViewKinds))
		stop := a.startProgressTicker(p)
		defer stop()
		failed := 0
		for _, kind := range projectViewKinds {
			def := views[kind]
			p.advance("Fetching " + def.title)
			a.queueUpdateDraw(func() {
				if cur, ok := p.current(); ok {
					a.statusProgress(cur)
				}
			})
			if _, _, err := def.fetch(a, projectID); err != nil {
				a.reportError(string(kind), projectID, "Failed to fetch "+def.title, err)
				failed++
			} else {
				a.markViewUpdated(kind, projectID)
			}
		}
		p.finish()
		a.queueUpdateDraw(func() {
			a.setView(appState.ViewKind)
			status := fmt.Sprintf("[green]Updated %d views for %s[-]", len(projectViewKinds)-failed, projectID)
			if failed > 0 {
				status += fmt.Sprintf(" [red](%d views failed, see log)[-]", failed)
			}
			a.statusText(status)
		})
	})
}

// refreshAllProjectsViews updates the cache of every per-project view for
// every cached project, one view per project at a time, showing the project
// and view being fetched in the status line. Fetch errors are logged and
// surfaced in the status and summary, counted in the final report.
func (a *app) refreshAllProjectsViews() {
	a.statusProgress("Updating all views for all projects...")
	a.goBackground(func() {
		projects, err := a.cache.ListProjects()
		if err != nil {
			a.reportError("all-projects", "all", "Failed to list projects", err)
			return
		}
		if len(projects) == 0 {
			a.queueUpdateDraw(func() {
				a.statusText("[red]No cached projects to update[-]")
			})
			return
		}
		total := len(projects) * len(projectViewKinds)
		p := newProgress(total)
		stop := a.startProgressTicker(p)
		defer stop()
		failed := 0
		for _, proj := range projects {
			for _, kind := range projectViewKinds {
				a.markAutoFetched(autoFetchKey(kind, proj.ProjectID))
			}
			for _, kind := range projectViewKinds {
				def := views[kind]
				p.advance(fmt.Sprintf("Fetching %s for %s", def.title, proj.ProjectID))
				a.queueUpdateDraw(func() {
					if cur, ok := p.current(); ok {
						a.statusProgress(cur)
					}
				})
				if _, _, err := def.fetch(a, proj.ProjectID); err != nil {
					a.reportError(string(kind), proj.ProjectID, "Failed to fetch "+def.title+" for "+proj.ProjectID, err)
					failed++
				} else {
					a.markViewUpdated(kind, proj.ProjectID)
				}
			}
		}
		p.finish()
		a.queueUpdateDraw(func() {
			a.setView(appState.ViewKind)
			status := fmt.Sprintf("[green]Updated %d views across %d projects[-]", total-failed, len(projects))
			if failed > 0 {
				status += fmt.Sprintf(" [red](%d views failed, see log)[-]", failed)
			}
			a.statusText(status)
		})
	})
}

func (a *app) tableRowCells(row int) []string {
	cells := make([]string, a.info.GetColumnCount())
	for c := range cells {
		cells[c] = a.info.GetCell(row, c).Text
	}
	return cells
}

func rowCellsMap(headers, cells []string) map[string]string {
	m := make(map[string]string, len(headers))
	for i, h := range headers {
		if i < len(cells) {
			m[h] = cells[i]
		}
	}
	return m
}

func rowCopyPayload(headers, cells []string, res any) (map[string]any, error) {
	jsonBytes, err := json.Marshal(res)
	if err != nil {
		return nil, err
	}
	var payload map[string]any
	if err := json.Unmarshal(jsonBytes, &payload); err != nil || payload == nil {
		payload = map[string]any{"Resource": res}
	}
	payload["Columns"] = rowCellsMap(headers, cells)
	return payload, nil
}

func (a *app) copyRow() {
	row, _ := a.info.GetSelection()
	if row <= 0 || row >= a.info.GetRowCount() {
		return
	}
	def := views[appState.ViewKind]
	if def.resource == nil {
		return
	}
	res, err := def.resource(a, a.tableRowCells(row))
	if err != nil {
		a.statusText("[red]Failed to copy: [-]" + err.Error())
		return
	}
	payload, err := rowCopyPayload(a.viewHeaders, a.tableRowCells(row), res)
	if err != nil {
		a.statusText("[red]Failed to copy: [-]" + err.Error())
		return
	}
	jsonBytes, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		a.statusText("[red]Failed to copy: [-]" + err.Error())
		return
	}
	if err := copyToClipboard(string(jsonBytes)); err != nil {
		a.statusText("[red]Failed to copy: [-]" + err.Error())
		return
	}
	a.statusText("[green]Copied JSON to clipboard[-]")
}

func (a *app) showRowDetails() {
	row, _ := a.info.GetSelection()
	if row <= 0 || row >= a.info.GetRowCount() {
		return
	}
	def := views[appState.ViewKind]
	if def.resource == nil {
		return
	}
	res, err := def.resource(a, a.tableRowCells(row))
	if err != nil {
		a.statusText("[red]Failed to load row details: [-]" + err.Error())
		return
	}
	var body string
	if def.details != nil {
		body = def.details(res)
	} else {
		jsonBytes, err := json.Marshal(res)
		if err != nil {
			a.statusText("[red]Failed to parse row details: [-]" + err.Error())
			return
		}
		var data any
		if err := json.Unmarshal(jsonBytes, &data); err != nil {
			a.statusText("[red]Failed to parse row details: [-]" + err.Error())
			return
		}
		var sb strings.Builder
		appendRowDetails(&sb, data, "")
		body = sb.String()
	}
	overlay, text := a.newOverlay(fmt.Sprintf(" %s details ", views[appState.ViewKind].title), body)
	a.pages.RemovePage("row")
	a.pages.AddPage("row", overlay, true, true)
	a.tapp.SetFocus(text)
}

// humanizeDetailKey turns raw JSON field names into readable labels:
// "ProjectID" -> "Project ID", "sizeGB" -> "Size GB", "external_ip" -> "External IP",
// "HTTPSPort" -> "HTTPS Port". Acronym runs stay glued in uppercase.
func humanizeDetailKey(key string) string {
	var sb strings.Builder
	words := splitDetailWords(key)
	for i, w := range words {
		if i > 0 {
			sb.WriteByte(' ')
		}
		if isAcronymRun(w) {
			sb.WriteString(strings.ToUpper(w))
		} else {
			runes := []rune(w)
			runes[0] = unicode.ToUpper(runes[0])
			sb.WriteRune(runes[0])
			sb.WriteString(string(runes[1:]))
		}
	}
	return sb.String()
}

// splitDetailWords splits camelCase, PascalCase, snake_case and kebab-case
// keys into lowercase word runs.
func splitDetailWords(key string) []string {
	var words []string
	var current strings.Builder
	flush := func() {
		if current.Len() > 0 {
			words = append(words, current.String())
			current.Reset()
		}
	}
	for i, r := range key {
		switch {
		case r == '_' || r == '-' || r == ' ':
			flush()
		case unicode.IsUpper(r) && i > 0 && (unicode.IsLower(rune(key[i-1])) || (i+1 < len(key) && unicode.IsLower(rune(key[i+1])) && unicode.IsUpper(rune(key[i-1])))):
			flush()
			current.WriteRune(r)
		default:
			current.WriteRune(r)
		}
	}
	flush()
	return words
}

// isAcronymRun reports whether a word is an uppercase acronym run such as
// "ip", "https", "gb" coming from "IP", "HTTPS", "GB" fields.
func isAcronymRun(word string) bool {
	switch strings.ToLower(word) {
	case "ip", "id", "gb", "tcp", "udp", "http", "https", "url", "uri", "api", "ssh", "vpn", "vpc", "gcp", "gke", "asn", "bgp", "nat", "dns", "iam", "os", "cpu", "gpu", "mb", "tb", "kb":
		return true
	}
	return false
}

// detailValueEmpty reports whether a JSON value carries no information and
// should be skipped instead of rendered as an empty label.
func detailValueEmpty(v any) bool {
	switch val := v.(type) {
	case nil:
		return true
	case string:
		return val == ""
	case []any:
		return len(val) == 0
	case map[string]any:
		return len(val) == 0
	case float64:
		return val == 0
	}
	return false
}

// appendRowDetails renders the JSON view of a row as an indented key: value
// tree. Keys are humanized, empty values are skipped, scalar slices join on
// one line, and consecutive upper-level sections are separated by a blank
// line so the modal reads in blocks instead of one long list.
func appendRowDetails(sb *strings.Builder, data any, indent string) {
	appendRowDetailsBlock(sb, data, indent, true)
}

func appendRowDetailsBlock(sb *strings.Builder, data any, indent string, topLevel bool) {
	switch v := data.(type) {
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if detailValueEmpty(v[k]) {
				continue
			}
			switch v[k].(type) {
			case map[string]any, []any:
				if topLevel && sb.Len() > 0 {
					sb.WriteByte('\n')
				}
				fmt.Fprintf(sb, "%s"+theme.detailLabelTag()+"%s:[-]\n", indent, humanizeDetailKey(k))
				appendRowDetailsBlock(sb, v[k], indent+"  ", false)
			default:
				fmt.Fprintf(sb, "%s"+theme.detailLabelTag()+"%s: [-]%v\n", indent, humanizeDetailKey(k), v[k])
			}
		}
	case []any:
		allScalar := true
		for _, item := range v {
			switch item.(type) {
			case map[string]any, []any:
				allScalar = false
			}
		}
		if allScalar {
			parts := make([]string, 0, len(v))
			for _, item := range v {
				if detailValueEmpty(item) {
					continue
				}
				parts = append(parts, fmt.Sprintf("%v", item))
			}
			if len(parts) > 0 {
				fmt.Fprintf(sb, "%s%s\n", indent, strings.Join(parts, ", "))
			}
			return
		}
		for i, item := range v {
			if detailValueEmpty(item) {
				continue
			}
			label := "-"
			if len(v) > 1 {
				label = fmt.Sprintf("%d.", i+1)
			}
			switch item.(type) {
			case map[string]any, []any:
				fmt.Fprintf(sb, "%s%s\n", indent, label)
				appendRowDetailsBlock(sb, item, indent+"  ", false)
			default:
				fmt.Fprintf(sb, "%s%s %v\n", indent, label, item)
			}
		}
	}
}

func (a *app) openConsole() {
	row, _ := a.info.GetSelection()
	if row <= 0 || row >= a.info.GetRowCount() {
		return
	}
	url := views[appState.ViewKind].consoleURL(a, row)
	if url == "" {
		a.statusText("[red]No console link for this row on the active cloud[-]")
		return
	}
	if err := openBrowser(url); err != nil {
		a.statusText("[red]Failed to open browser: [-]" + err.Error())
		return
	}
	a.statusText(fmt.Sprintf("[green]Opened %s console in browser[-]", consoleLabel()))
}

func (a *app) openFileInEditor(path string) error {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "vi"
	}
	args := append(strings.Fields(editor), path)
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	var runErr error
	a.tapp.Suspend(func() {
		runErr = cmd.Run()
	})
	return runErr
}

func (a *app) openLogFile() {
	path, err := providers.LogFilePath()
	if err != nil {
		a.statusText("[red]Failed to locate log file: [-]" + err.Error())
		return
	}
	if err := a.openFileInEditor(path); err != nil {
		a.statusText("[red]Editor exited with error: [-]" + err.Error())
		return
	}
	a.statusText("[green]Log file closed[-]")
}

func (a *app) openConfigFile() {
	path, err := providers.ConfigFilePath()
	if err != nil {
		a.statusText("[red]Failed to locate config file: [-]" + err.Error())
		return
	}
	if err := a.openFileInEditor(path); err != nil {
		a.statusText("[red]Editor exited with error: [-]" + err.Error())
		return
	}
	a.reloadConfig()
}

func (a *app) reloadConfig() {
	config, err := providers.LoadConfig(defaultThemeConfig(), defaultShortcutConfig(), defaultAutoUpdateConfig(), defaultInfobarConfig(), defaultInfoConfig(), defaultGraphConfig())
	if err != nil {
		a.statusText("[red]Failed to reload config: [-]" + err.Error())
		return
	}
	applyShortcutConfig(config.Shortcuts)
	setConfiguredThemes(config)
	applyAutoUpdateConfig(config.AutoUpdate)
	a.staleAutoRefresh = config.AutoUpdate.Enabled
	infobarSortOrder = config.Infobar.SortOrder
	a.setInfobarEnabled(config.Infobar.ShowShortcuts)
	a.setInfoColumnBorders(config.Info.ColumnBorders)
	graphColorsEnabled = config.Graph.Colors
	a.applyThemeToWidgets()
	a.applyThemeChrome()
	a.statusText("[green]Config reloaded[-]")
}

func (a *app) toggleHelp() {
	if name, _ := a.pages.GetFrontPage(); name == "help" {
		a.pages.HidePage("help")
		a.tapp.SetFocus(a.info)
		return
	}
	a.refreshShortcuts()
	a.resizeHelpOverlay()
	// Re-adding puts help above any full-screen page opened after boot
	// (relations graph): ShowPage alone would leave it underneath.
	a.pages.RemovePage("help")
	a.pages.AddPage("help", a.helpColumn, true, false)
	a.pages.ShowPage("help")
	a.tapp.SetFocus(a.helpText)
}

func (a *app) quit() {
	a.tapp.Stop()
}

func (a *app) escapePressed() {
	if name, _ := a.pages.GetFrontPage(); name == "help" {
		a.toggleHelp()
		return
	}
	// Detail overlays sit on top of the search panel, so they close first:
	// Esc on an overlay dismisses it, the next Esc closes the search panel.
	if name, _ := a.pages.GetFrontPage(); name == "settings" {
		a.closeSettings()
		return
	}
	// The cloud picker sits under the settings page in the close order
	// but above the detail overlays: it is modal like them, and Esc
	// must never leak a switch while dismissing it.
	if name, _ := a.pages.GetFrontPage(); name == cloudPickerPage {
		a.closeCloudPicker()
		return
	}
	if name, _ := a.pages.GetFrontPage(); name == "vm" || name == "ip" || name == "lb" || name == "dns" || name == "cluster" || name == "row" || name == "route" || name == "pods" || name == "relations" {
		a.pages.RemovePage(name)
		a.tapp.SetFocus(a.info)
		return
	}
	if a.searchOpen.Load() {
		a.closeSearch()
		return
	}
	a.cmd.SetBorder(false)
	if appState.CmdMode == modeFilter {
		a.clearFilterStash()
		a.exitFilterMode()
		a.cmd.SetText("")
		a.applyFilter()
	}
	a.tapp.SetFocus(a.info)
	a.refreshInfobar()
}

func (a *app) done(key tcell.Key) {
	switch key {
	case tcell.KeyEnter:
		if appState.CmdMode == modeFilter {
			a.filterEnter()
		} else {
			a.commandEnter()
		}
	case tcell.KeyEscape:
		a.tapp.SetFocus(a.info)
	default:
		a.tapp.SetFocus(a.cmd)
	}
}

func (a *app) filterEnter() {
	a.tapp.SetFocus(a.info)
}

var viewCommands = map[string]func(a *app){
	"ips":                     (*app).showIPs,
	"networks":                (*app).showNetworks,
	"vpcs":                    (*app).showNetworks,
	"peerings":                showPeerings,
	"peering":                 showPeerings,
	"routes":                  showRoutes,
	"firewalls":               showFirewalls,
	"accounts":                showAccounts,
	"sa":                      showAccounts,
	"vms":                     showVMs,
	"buckets":                 showBuckets,
	"lbs":                     showLBs,
	"loadbalancers":           showLBs,
	"clusters":                showClusters,
	"gke":                     showClusters,
	"dns":                     showDNSZones,
	"zones":                   showDNSZones,
	"routers":                 showCloudRouters,
	"cloud-routers":           showCloudRouters,
	"vpns":                    showVPNs,
	"vpn":                     showVPNs,
	"psc":                     showPSC,
	"private-service-connect": showPSC,
	"igs":                     showInstanceGroups,
	"instance-groups":         showInstanceGroups,
	"reservations":            showReservations,
	"res":                     showReservations,
	"images":                  showImages,
	"image":                   showImages,
	"public-images":           showPublicImages,
	"pub-images":              showPublicImages,
	"instance-templates":      showInstanceTemplates,
	"templates":               showInstanceTemplates,
	"disks":                   showDisks,
	"disk":                    showDisks,
	"snapshots":               showSnapshots,
	"snapshot":                showSnapshots,
	"iam":                     showIAM,
	"policies":                showIAM,
	"roles":                   showRoles,
	"role":                    showRoles,
	"projects":                func(a *app) { a.setView(viewProjects) },
}

func (a *app) commandEnter() {
	text := strings.TrimSpace(a.cmd.GetText())
	fields := strings.Fields(text)
	switch {
	case net.ParseIP(text) != nil:
		a.showIPs()
	case len(fields) > 1 || viewCommands[text] == nil:
		a.runCommand(fields)
	default:
		viewCommands[text](a)
	}
	a.tapp.SetFocus(a.info)
	a.refreshInfobar()
}
