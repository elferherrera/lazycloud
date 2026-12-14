package app

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	cloudpkg "github.com/elferherrera/lazycloud/pkg/cloud"
)

// withScreen attaches a simulation screen the way the running app has
// one before any overlay opens: overlays size themselves from a.screen,
// so a picker built without it would use the unclamped default width.
func withScreen(t *testing.T, a *app, width, height int) tcell.Screen {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)
	screen.SetSize(width, height)
	a.screen = screen
	t.Cleanup(func() { a.screen = nil })
	return screen
}

// drawOverlayScreen renders the page stack after the overlay is built.
func drawOverlayScreen(t *testing.T, a *app, screen tcell.Screen, width, height int) string {
	t.Helper()
	a.pages.SetRect(0, 0, width, height)
	a.pages.Draw(screen)
	screen.Show()
	var sb strings.Builder
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			r, _, _, _ := screen.GetContent(x, y)
			sb.WriteRune(r)
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

// TestCloudPickerRendersRowsOnScreen draws the picker through a
// simulation screen and checks what a user actually sees: every
// registered cloud, the active marker with its source, and the hint
// line. Row text assertions alone would pass even if the panel were
// never drawn.
func TestCloudPickerRendersRowsOnScreen(t *testing.T) {
	a := newCloudTestApp(t)
	stubCloudSeams(t, "nebius")
	appState.Cloud = cloudpkg.Nebius
	screen := withScreen(t, a, 120, 30)
	a.openCloudPicker()

	rendered := drawOverlayScreen(t, a, screen, 120, 30)
	for _, want := range []string{"clouds", "gcp", "nebius (active, from config)", "cache-nebius.db", "enter switch", "esc close", "flag > " + cloudpkg.EnvCloud} {
		if !strings.Contains(rendered, want) {
			t.Errorf("picker screen missing %q:\n%s", want, rendered)
		}
	}
	if strings.Contains(rendered, "[active") {
		t.Errorf("marker leaked a color tag into the row:\n%s", rendered)
	}
}

// TestCloudPickerFitsNarrowTerminal pins the clamping: the overlay
// must stay inside the screen on a narrow terminal instead of pushing
// its left edge off-screen, which clips the cloud names.
func TestCloudPickerFitsNarrowTerminal(t *testing.T) {
	a := newCloudTestApp(t)
	stubCloudSeams(t, "")
	screen := withScreen(t, a, 60, 20)
	a.openCloudPicker()

	rendered := drawOverlayScreen(t, a, screen, 60, 20)
	for _, line := range strings.Split(rendered, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "onfig/") {
			t.Errorf("row text clipped on the left:\n%s", rendered)
		}
	}
	if !strings.Contains(rendered, "gcp") {
		t.Errorf("narrow screen lost the cloud names:\n%s", rendered)
	}
}

// TestCloudPickerNavigationMovesSelection drives the list with the
// arrows a user would press and checks the selection follows, so
// Enter switches to the row under the cursor.
func TestCloudPickerNavigationMovesSelection(t *testing.T) {
	a := newCloudTestApp(t)
	stubCloudSeams(t, "gcp")
	appState.Cloud = cloudpkg.GCP
	a.openCloudPicker()
	if got := a.cloudList.GetCurrentItem(); got != 0 {
		t.Fatalf("initial selection = %d, want the first row", got)
	}
	a.cloudList.InputHandler()(tcell.NewEventKey(tcell.KeyDown, 0, tcell.ModNone), nil)
	if got := a.cloudList.GetCurrentItem(); got != 1 {
		t.Fatalf("selection after down = %d, want 1", got)
	}
	// j is the vim alias the picker maps to Down.
	a.cloudList.InputHandler()(tcell.NewEventKey(tcell.KeyRune, 'j', tcell.ModNone), nil)
	if got := a.cloudList.GetCurrentItem(); got != len(cloudpkg.Names())-1 {
		t.Errorf("selection after j = %d, want the last row", got)
	}
}
