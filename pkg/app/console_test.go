package app

import (
	"testing"

	"github.com/elferherrera/lazycloud/pkg/cloud"
	"github.com/elferherrera/lazycloud/pkg/providers"
)

// stubActiveConsole pins the console seam around a test; activeConsole
// and appState are package globals, the same save/restore stubCloudSeams
// applies to the cloud seams.
func stubActiveConsole(t *testing.T, c cloud.Console, appCloud string) {
	t.Helper()
	savedConsole, savedCloud, savedProject := activeConsole, appState.Cloud, appState.ProjectID
	t.Cleanup(func() {
		activeConsole, appState.Cloud, appState.ProjectID = savedConsole, savedCloud, savedProject
	})
	activeConsole = c
	appState.Cloud = appCloud
}

func TestVMConsoleURLThroughActiveConsole(t *testing.T) {
	a := newFilterTestApp(t)
	appState.ViewKind = viewVMs
	appState.ProjectID = "p1"
	a.setView(viewVMs)
	a.info.Select(1, 0)

	gcp, err := cloud.Get(cloud.GCP)
	if err != nil {
		t.Fatalf("Get(gcp): %v", err)
	}
	nebius, err := cloud.Get(cloud.Nebius)
	if err != nil {
		t.Fatalf("Get(nebius): %v", err)
	}

	stubActiveConsole(t, gcp.Console, cloud.GCP)
	if got, want := views[viewVMs].consoleURL(a, 1), providers.GCPVMURL("p1", "europe-west2-b", "gke-cl-1-pool-a-aaa"); got != want {
		t.Errorf("gcp consoleURL = %q, want %q", got, want)
	}

	stubActiveConsole(t, nebius.Console, cloud.Nebius)
	if got, want := views[viewVMs].consoleURL(a, 1), "https://console.nebius.com/"; got != want {
		t.Errorf("nebius consoleURL = %q, want %q", got, want)
	}
}

func TestConsoleLabel(t *testing.T) {
	gcp, err := cloud.Get(cloud.GCP)
	if err != nil {
		t.Fatalf("Get(gcp): %v", err)
	}
	nebius, err := cloud.Get(cloud.Nebius)
	if err != nil {
		t.Fatalf("Get(nebius): %v", err)
	}

	stubActiveConsole(t, gcp.Console, cloud.GCP)
	if got := consoleLabel(); got != "GCP" {
		t.Errorf("consoleLabel() = %q, want GCP", got)
	}

	stubActiveConsole(t, nebius.Console, cloud.Nebius)
	if got := consoleLabel(); got != "Nebius" {
		t.Errorf("consoleLabel() = %q, want Nebius", got)
	}

	// A console without a Label falls back to the appState cloud
	// name; the pre-switch empty name means gcp.
	stubActiveConsole(t, cloud.Console{}, "")
	if got := consoleLabel(); got != "GCP" {
		t.Errorf("consoleLabel() = %q, want GCP for the empty cloud fallback", got)
	}
	stubActiveConsole(t, cloud.Console{}, "nebius")
	if got := consoleLabel(); got != "NEBIUS" {
		t.Errorf("consoleLabel() = %q, want NEBIUS for a label-less console", got)
	}
}
