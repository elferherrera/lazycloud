package app

import (
	"fmt"
	"strings"

	"github.com/elferherrera/lazycloud/pkg/cloud"
	"github.com/elferherrera/lazycloud/pkg/providers"
)

// The cloud seams mirror provider_seams.go: tests stub them so the
// boot and switch paths never read a real config or touch a registry
// lookup directly.
var (
	resolveConfiguredCloud = providers.LoadConfiguredCloud
	saveConfiguredCloud    = providers.SaveConfiguredCloud
	envCloud               = cloud.FromEnv
	cloudGet               = cloud.Get
)

// defaultConsole seeds the g shortcut before any cloud was bound;
// empty appState.Cloud means gcp, the same fallback Get applies.
func defaultConsole() cloud.Console {
	p, err := cloud.Get(cloud.GCP)
	if err != nil {
		return cloud.Console{}
	}
	return p.Console
}

// activeConsole mirrors the fetcher seams: tests stub it, and
// bindCloudSeams repoints it when the cloud switches.
var activeConsole = defaultConsole()

// resolveActiveCloud runs the precedence chain for the TUI: the flag
// value Run received, then LAZYCLOUD_CLOUD, then the config key, then
// the gcp default. A bad env value fails boot with a message naming
// the env var; a bad flag value names the flag.
func resolveActiveCloud(flag string) (cloud.Resolved, error) {
	configured, err := resolveConfiguredCloud()
	if err != nil {
		return cloud.Resolved{}, fmt.Errorf("loading configured cloud: %w", err)
	}
	return cloud.Resolve(flag, envCloud(), configured)
}

// bindCloudSeams points the shared fetcher vars at the provider's
// fetchers. Seams with no registry field (firewalls, peerings, the
// load balancer trio) keep whatever they hold: only gcp backs those
// views, and cloudSupported keeps them out of reach of other clouds.
func bindCloudSeams(p cloud.Provider) {
	f := p.Fetchers
	listGcloudProjects = f.Projects
	listProjectVMs = f.VMs
	listProjectDisks = f.Disks
	listProjectClusters = f.Clusters
	listProjectNetworks = f.Networks
	listProjectSubnetworks = f.Subnetworks
	listProjectBuckets = f.Buckets
	listProjectServiceAccounts = f.ServiceAccounts
	listProjectIAMPolicy = f.IAMBindings
	activeConsole = p.Console
}

// consoleLink resolves a row's console URL through the active
// cloud, so view closures stay provider-agnostic.
func consoleLink(kind string, ref cloud.ConsoleRef) string {
	return activeConsole.Link(kind, ref)
}

// consoleLabel names the cloud in status text; the pre-switch empty
// appState.Cloud is gcp, and a cloud without a Label falls back to
// its name so the status never shows a blank.
func consoleLabel() string {
	if activeConsole.Label != "" {
		return activeConsole.Label
	}
	if appState.Cloud == "" {
		return "GCP"
	}
	return strings.ToUpper(appState.Cloud)
}

// cloudViewKinds are the views the registry's Fetchers struct cannot
// back: no cloud except gcp implements them. The guard in setView
// refuses these kinds on any other cloud, so their seams never run
// against a foreign cache.
var cloudViewKinds = map[viewKind]bool{
	viewPeerings:             true,
	viewPeeringsAll:          true,
	viewRoutes:               true,
	viewRoutesAll:            true,
	viewFirewalls:            true,
	viewFirewallsAll:         true,
	viewLBs:                  true,
	viewLBsAll:               true,
	viewNodePools:            true,
	viewWorkloads:            true,
	viewDNSZones:             true,
	viewDNSZonesAll:          true,
	viewDNSRecords:           true,
	viewCloudRouters:         true,
	viewCloudRoutersAll:      true,
	viewVPNs:                 true,
	viewVPNsAll:              true,
	viewPSC:                  true,
	viewPSCAll:               true,
	viewInstanceGroups:       true,
	viewInstanceGroupsAll:    true,
	viewReservations:         true,
	viewReservationsAll:      true,
	viewImages:               true,
	viewImagesAll:            true,
	viewPublicImages:         true,
	viewInstanceTemplates:    true,
	viewInstanceTemplatesAll: true,
	viewSnapshots:            true,
	viewSnapshotsAll:         true,
	viewRoles:                true,
	viewRolesAll:             true,
	viewBucketIAM:            true,
}

// cloudSupported reports whether the active cloud's fetchers back the
// view. GCP (and the pre-switch empty value) supports everything; any
// other cloud only supports the kinds outside cloudViewKinds.
func cloudSupported(kind viewKind) bool {
	if appState.Cloud == "" || appState.Cloud == cloud.GCP {
		return true
	}
	return !cloudViewKinds[kind]
}

// statusSticky shows a status line that stays up. statusText only
// keeps red and green messages visible, so the yellow notices (cloud
// listing, GCP-only guard) force the row open themselves.
func (a *app) statusSticky(text string) {
	a.statusText(text)
	a.statusShowing = true
	a.updateStatusHeight()
}

// runCloudCommand handles :cloud. No argument opens the cloud picker;
// one argument switches the active cloud, which means a new cache db
// and a rebind of the fetcher seams.
func (a *app) runCloudCommand(args []string) {
	if len(args) == 0 {
		a.openCloudPicker()
		return
	}
	if len(args) > 1 {
		a.statusText("[red]usage: cloud <name>[-]")
		return
	}
	a.switchCloud(args[0])
}

// switchCloud rebinds the app to the named cloud and persists the
// choice, so the next boot opens the same cloud. Everything that can
// fail runs before any state changes, so a failure leaves the old
// cloud, cache, and view exactly as they were. A failed config write
// keeps the session switch: the user asked for this cloud now, the
// file only carries the choice forward.
func (a *app) switchCloud(name string) {
	res, newCache, err := a.prepareCloudSwitch(name)
	if err != nil {
		a.statusText(fmt.Sprintf("[red]cloud %s: %v[-]", name, err))
		return
	}
	a.applyCloudSwitch(res, newCache)
	a.cloudSwitched = true
	a.refreshInfobar()
	if err := saveConfiguredCloud(res.Provider.Name); err != nil {
		a.statusSticky(fmt.Sprintf("[yellow]Switched to %s, config not saved: %v[-]", res.Provider.Name, err))
		return
	}
	a.statusText(fmt.Sprintf("[green]Switched to %s[-]", res.Provider.Name))
}

// prepareCloudSwitch runs the failing half of a switch without
// touching app state: validate the name, drain background fetchers,
// then open and seed the new cache. The caller that errors out here
// keeps the old cloud fully intact.
func (a *app) prepareCloudSwitch(name string) (cloud.Resolved, *providers.Cache, error) {
	p, err := cloudGet(name)
	if err != nil {
		return cloud.Resolved{}, nil, err
	}
	// Background fetchers hold the old cache, so they must be done
	// before it closes. While the UI loop runs, tview's updates
	// channel (buffered at 100) keeps any late queueUpdateDraw from
	// blocking a fetch goroutine on the UI thread that is waiting
	// here.
	a.bg.Wait()
	if p.NewCache == nil {
		return cloud.Resolved{}, nil, fmt.Errorf("cloud %s has no cache", name)
	}
	newCache, err := p.NewCache()
	if err != nil {
		return cloud.Resolved{}, nil, fmt.Errorf("opening cache: %w", err)
	}
	if err := newCache.SeedViewUpdates(viewKindNames()); err != nil {
		newCache.Close()
		return cloud.Resolved{}, nil, fmt.Errorf("seeding view updates: %w", err)
	}
	return cloud.Resolved{Provider: p, Source: cloud.SourceConfig}, newCache, nil
}

// applyCloudSwitch commits a prepared switch. The new cache goes in
// before the old one closes, so there is no window with no db, and
// state resets to the projects view because every other view's rows
// came from the old cloud's cache.
func (a *app) applyCloudSwitch(res cloud.Resolved, newCache *providers.Cache) {
	bindCloudSeams(res.Provider)
	if a.searchOpen.Load() {
		a.closeSearch()
	}
	// Search rows and the index belong to the old cloud's cache; the
	// next search rebuilds both from the new one.
	a.searchIndex = nil
	a.searchHits = nil
	a.searchRowGroups = nil
	a.searchGroupRows = nil
	a.searchRowProjects = nil
	old := a.cache
	a.cache = newCache
	appState.Cloud = res.Provider.Name
	appState.Name = ""
	appState.ProjectID = ""
	appState.ProjectNumber = ""
	appState.AllProjects = false
	appState.Cluster = ""
	appState.ClusterProject = ""
	appState.Zone = ""
	appState.ZoneProject = ""
	appState.Bucket = ""
	appState.BucketProject = ""
	a.autoFetched = map[string]bool{}
	renderSummary(a.summary)
	a.setView(viewProjects)
	if old != nil {
		old.Close()
	}
}
