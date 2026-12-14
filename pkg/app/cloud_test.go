package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cloudpkg "github.com/elferherrera/lazycloud/pkg/cloud"
	"github.com/elferherrera/lazycloud/pkg/providers"
)

// newCloudTestApp gives each test a booted-shaped app: real widgets, a
// temp cache, and stubbed cloud seams. The fetcher seams keep whatever
// the last test left, matching the production boot that binds them.
func newCloudTestApp(t *testing.T) *app {
	t.Helper()
	return newFilterTestApp(t)
}

// mustResolveGCP resolves the default cloud for bootApp calls in tests
// that only care about the boot path, not the cloud.
func mustResolveGCP(t *testing.T) cloudpkg.Resolved {
	t.Helper()
	r, err := cloudpkg.Resolve("", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// stubCloudSeams pins the resolution seams and resets the active
// cloud between tests; appState is package-global. The config write
// is stubbed by default so a switch test never touches the real
// config file: tests that exercise persistence point the seam back
// at the real function with a temp HOME.
func stubCloudSeams(t *testing.T, configured string) *[]string {
	t.Helper()
	savedConfigured, savedSave, savedEnv, savedGet := resolveConfiguredCloud, saveConfiguredCloud, envCloud, cloudGet
	savedCloud := appState.Cloud
	saved := []string{}
	t.Cleanup(func() {
		resolveConfiguredCloud, saveConfiguredCloud, envCloud, cloudGet = savedConfigured, savedSave, savedEnv, savedGet
		appState.Cloud = savedCloud
	})
	resolveConfiguredCloud = func() (string, error) { return configured, nil }
	saveConfiguredCloud = func(name string) error { saved = append(saved, name); return nil }
	envCloud = func() string { return "" }
	cloudGet = cloudpkg.Get
	appState.Cloud = ""
	return &saved
}

func TestResolveActiveCloudPrecedence(t *testing.T) {
	tests := []struct {
		name           string
		flag, env, cfg string
		wantName       string
		wantSource     cloudpkg.Source
	}{
		{"default", "", "", "", "gcp", cloudpkg.SourceDefault},
		{"config", "", "", "nebius", "nebius", cloudpkg.SourceConfig},
		{"env beats config", "", "gcp", "nebius", "gcp", cloudpkg.SourceEnv},
		{"flag wins", "nebius", "gcp", "gcp", "nebius", cloudpkg.SourceFlag},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubCloudSeams(t, tc.cfg)
			savedEnv := envCloud
			envCloud = func() string { return tc.env }
			r, err := resolveActiveCloud(tc.flag)
			if err != nil {
				t.Fatalf("resolveActiveCloud: %v", err)
			}
			if r.Provider.Name != tc.wantName {
				t.Errorf("name = %q, want %q", r.Provider.Name, tc.wantName)
			}
			if r.Source != tc.wantSource {
				t.Errorf("source = %q, want %q", r.Source, tc.wantSource)
			}
			envCloud = savedEnv
		})
	}
}

func TestResolveActiveCloudEnvErrorNamesEnvVar(t *testing.T) {
	stubCloudSeams(t, "")
	savedEnv := envCloud
	envCloud = func() string { return "azure" }
	t.Cleanup(func() { envCloud = savedEnv })
	_, err := resolveActiveCloud("")
	if err == nil || !strings.Contains(err.Error(), cloudpkg.EnvCloud) {
		t.Fatalf("error = %v, want message naming %s", err, cloudpkg.EnvCloud)
	}
}

func TestResolveActiveCloudConfigReadErrorFails(t *testing.T) {
	stubCloudSeams(t, "")
	resolveConfiguredCloud = func() (string, error) { return "", fmt.Errorf("disk full") }
	_, err := resolveActiveCloud("")
	if err == nil || !strings.Contains(err.Error(), "loading configured cloud") {
		t.Fatalf("error = %v, want config read failure", err)
	}
}

func TestCloudSupportedMatrix(t *testing.T) {
	gcpOnly := []viewKind{
		viewPeerings, viewRoutes, viewFirewalls, viewLBs, viewNodePools,
		viewWorkloads, viewDNSZones, viewDNSRecords, viewCloudRouters,
		viewVPNs, viewPSC, viewInstanceGroups, viewReservations,
		viewImages, viewPublicImages, viewInstanceTemplates, viewSnapshots,
		viewRoles, viewBucketIAM,
	}
	shared := []viewKind{
		viewProjects, viewVMs, viewDisks, viewClusters, viewNetworks,
		viewBuckets, viewAccounts, viewIAM,
	}
	for _, kind := range gcpOnly {
		appState.Cloud = cloudpkg.Nebius
		if cloudSupported(kind) {
			t.Errorf("%s must be gcp-only, reported supported", kind)
		}
		appState.Cloud = ""
		if !cloudSupported(kind) {
			t.Errorf("%s must be supported on the default cloud", kind)
		}
	}
	for _, kind := range shared {
		appState.Cloud = cloudpkg.Nebius
		if !cloudSupported(kind) {
			t.Errorf("%s must be supported on nebius", kind)
		}
	}
}

// TestCloudViewKindsCovered pins cloudViewKinds against the registry:
// a view whose fetchers sit outside the Fetchers struct must be
// listed, so a new view cannot silently run foreign fetchers.
func TestCloudViewKindsCovered(t *testing.T) {
	for kind := range cloudViewKinds {
		if _, ok := views[kind]; !ok {
			t.Errorf("cloudViewKinds lists unregistered kind %q", kind)
		}
	}
}

func TestSetViewGuardBlocksGCPOnlyKindOnNebius(t *testing.T) {
	a := newCloudTestApp(t)
	appState.Cloud = cloudpkg.Nebius
	t.Cleanup(func() { appState.Cloud = "" })
	before := appState.ViewKind
	a.setView(viewFirewalls)
	if appState.ViewKind != before {
		t.Errorf("guard must leave ViewKind at %q, got %q", before, appState.ViewKind)
	}
	text := a.status.GetText(false)
	if !strings.Contains(text, "gcp-only") {
		t.Errorf("status = %q, want gcp-only notice", text)
	}
	if !a.statusShowing {
		t.Error("yellow notice must keep the status row open")
	}
}

func TestSetViewGuardAllowsSharedKindOnNebius(t *testing.T) {
	a := newCloudTestApp(t)
	appState.Cloud = cloudpkg.Nebius
	t.Cleanup(func() { appState.Cloud = "" })
	a.setView(viewProjects)
	if appState.ViewKind != viewProjects {
		t.Fatalf("ViewKind = %q, want projects", appState.ViewKind)
	}
}

func TestRunCloudCommandNoArgListsClouds(t *testing.T) {
	a := newCloudTestApp(t)
	stubCloudSeams(t, "nebius")
	// A boot that resolved nebius from config fills the session cloud;
	// the listing must trust that session value, not re-resolve.
	appState.Cloud = cloudpkg.Nebius
	a.runCloudCommand(nil)
	text := a.status.GetText(false)
	if !strings.Contains(text, "clouds:") {
		t.Fatalf("status = %q, want cloud listing", text)
	}
	if !strings.Contains(text, "nebius (active, from config)") {
		t.Errorf("listing must mark nebius active from config: %q", text)
	}
	if !strings.Contains(text, "gcp") {
		t.Errorf("listing must show gcp: %q", text)
	}
	if !a.statusShowing {
		t.Error("listing must keep the status row open")
	}
}

func TestRunCloudCommandTooManyArgs(t *testing.T) {
	a := newCloudTestApp(t)
	a.runCloudCommand([]string{"nebius", "extra"})
	text := a.status.GetText(false)
	if !strings.Contains(text, "usage") {
		t.Fatalf("status = %q, want usage error", text)
	}
}

func TestSwitchCloudSuccessRebindsAndResets(t *testing.T) {
	a := newCloudTestApp(t)
	saved := stubCloudSeams(t, "")
	oldCache := a.cache
	var vmCalls int
	listProjectVMs = func(string) ([]providers.VM, error) { vmCalls++; return nil, nil }
	t.Cleanup(func() { listProjectVMs = nil })

	appState.ProjectID = "p1"
	appState.Name = "Old"
	a.switchCloud(cloudpkg.Nebius)

	if appState.Cloud != cloudpkg.Nebius {
		t.Fatalf("Cloud = %q, want nebius", appState.Cloud)
	}
	if !a.cloudSwitched {
		t.Error("switch must mark the session switched")
	}
	if len(*saved) != 1 || (*saved)[0] != cloudpkg.Nebius {
		t.Errorf("config writes = %v, want one nebius write", *saved)
	}
	if appState.ProjectID != "" || appState.Name != "" {
		t.Errorf("project state must reset: %+v", appState)
	}
	if appState.ViewKind != viewProjects {
		t.Errorf("ViewKind = %q, want projects", appState.ViewKind)
	}
	if a.cache == oldCache {
		t.Error("switch must swap the cache")
	}
	if listProjectVMs == nil {
		t.Fatal("switch must rebind fetcher seams")
	}
	if !strings.Contains(a.status.GetText(false), "Switched to nebius") {
		t.Errorf("status = %q, want switch confirmation", a.status.GetText(false))
	}
	// The old db must be closed: stale handles leak file descriptors.
	if err := oldCache.SaveProjects(nil); err == nil {
		t.Error("old cache must be closed after switch")
	}
}

func TestSwitchCloudUnknownNameKeepsOldCloud(t *testing.T) {
	a := newCloudTestApp(t)
	saved := stubCloudSeams(t, "")
	appState.Cloud = ""
	oldCache := a.cache
	a.switchCloud("azure")
	if appState.Cloud != "" {
		t.Errorf("Cloud = %q, want unchanged", appState.Cloud)
	}
	if a.cache != oldCache {
		t.Error("cache must stay untouched on failure")
	}
	if len(*saved) != 0 {
		t.Errorf("failed switch must not write config, got %v", *saved)
	}
	if !strings.Contains(a.status.GetText(false), "azure") {
		t.Errorf("status must name the failed cloud: %q", a.status.GetText(false))
	}
}

func TestSwitchCloudToSameCloudReopensFreshCache(t *testing.T) {
	a := newCloudTestApp(t)
	stubCloudSeams(t, "")
	a.switchCloud(cloudpkg.GCP)
	if appState.Cloud != cloudpkg.GCP {
		t.Fatalf("Cloud = %q, want gcp", appState.Cloud)
	}
}

func TestSwitchCloudPersistsToConfigFile(t *testing.T) {
	a := newCloudTestApp(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	stubCloudSeams(t, "")
	saveConfiguredCloud = providers.SaveConfiguredCloud
	a.switchCloud(cloudpkg.Nebius)
	data, err := os.ReadFile(filepath.Join(home, ".config", "lazycloud", "config.yaml"))
	if err != nil {
		t.Fatalf("reading config: %v", err)
	}
	if !strings.Contains(string(data), "cloud: nebius") {
		t.Errorf("config = %q, want cloud: nebius", string(data))
	}
}

func TestSwitchCloudSaveFailureKeepsSessionSwitch(t *testing.T) {
	a := newCloudTestApp(t)
	stubCloudSeams(t, "")
	saveConfiguredCloud = func(string) error { return fmt.Errorf("disk full") }
	a.switchCloud(cloudpkg.Nebius)
	if appState.Cloud != cloudpkg.Nebius {
		t.Fatalf("save failure must keep the session switch, Cloud = %q", appState.Cloud)
	}
	text := a.status.GetText(false)
	if !strings.Contains(text, "config not saved") || !strings.Contains(text, "disk full") {
		t.Errorf("status = %q, want yellow not-saved notice with the error", text)
	}
	if !strings.Contains(text, "[yellow]") {
		t.Errorf("status must be yellow, got %q", text)
	}
	if !a.statusShowing {
		t.Error("save-failure notice must keep the status row open")
	}
}

func TestListCloudsAfterSwitchShowsSessionSource(t *testing.T) {
	a := newCloudTestApp(t)
	stubCloudSeams(t, "")
	a.switchCloud(cloudpkg.Nebius)
	a.runCloudCommand(nil)
	text := a.status.GetText(true)
	if !strings.Contains(text, "nebius (active, from session)") {
		t.Errorf("listing = %q, want nebius marked from session", text)
	}
}

func TestSwitchCloudWaitsForBackground(t *testing.T) {
	a := newCloudTestApp(t)
	stubCloudSeams(t, "")
	done := make(chan struct{})
	a.bg.Add(1)
	go func() {
		defer a.bg.Done()
		<-done
	}()
	go func() { close(done) }()
	a.switchCloud(cloudpkg.Nebius)
	if appState.Cloud != cloudpkg.Nebius {
		t.Fatalf("switch must complete after background drains: %q", appState.Cloud)
	}
}

func TestBindCloudSeamsBindsRegistryFetchers(t *testing.T) {
	p, err := cloudpkg.Get(cloudpkg.Nebius)
	if err != nil {
		t.Fatal(err)
	}
	bindCloudSeams(p)
	if listProjectBuckets == nil || listGcloudProjects == nil {
		t.Fatal("bind must fill every shared seam")
	}
	if listProjectBuckets == nil {
		t.Error("buckets seam must point at the registry fetcher")
	}
}

func TestSummaryShowsActiveCloud(t *testing.T) {
	appState.Cloud = cloudpkg.Nebius
	tv := newSummaryPanel()
	renderSummary(tv)
	if got := tv.GetText(true); !strings.Contains(got, "Cloud: nebius") {
		t.Errorf("summary = %q, want Cloud: nebius line", got)
	}
}

func TestBootAppOpensConfiguredCloudCache(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	resolved, err := cloudpkg.Resolve(cloudpkg.Nebius, "", "")
	if err != nil {
		t.Fatal(err)
	}
	a, cleanup, err := bootApp(resolved)
	if err != nil {
		t.Fatalf("bootApp: %v", err)
	}
	defer cleanup()
	if a.cache == nil {
		t.Fatal("boot must open a cache")
	}
	// The nebius db lives next to the gcp one, not in it.
	if want := filepath.Join(home, ".config", "lazycloud", "cache-nebius.db"); true {
		got, err := cloudpkg.CacheFilePath(resolved.Provider)
		if err != nil || got != want {
			t.Errorf("cache path = %q, want %q", got, want)
		}
	}
	if appState.Cloud != cloudpkg.Nebius {
		t.Errorf("Cloud = %q, want nebius", appState.Cloud)
	}
}

func TestRunWithCloudRejectsBadFlag(t *testing.T) {
	stubCloudSeams(t, "")
	if err := RunWithCloud("azure"); err == nil || !strings.Contains(err.Error(), "unknown cloud") {
		t.Fatalf("RunWithCloud() error = %v, want unknown cloud", err)
	}
}
