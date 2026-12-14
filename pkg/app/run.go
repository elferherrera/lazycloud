package app

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/elferherrera/lazycloud/pkg/cloud"
	"github.com/elferherrera/lazycloud/pkg/providers"
)

func checkNestedExecution() error {
	if os.Getenv("LAZYCLOUD_CONTEXT") != "true" {
		return nil
	}
	return errors.New("Detected nested lazycloud execution. Exit this context to start lazycloud")
}

// newTApp builds the tview application. A package var so tests can hand
// run() an application already wired to a simulation screen.
var newTApp = tview.NewApplication

func Run() error {
	return RunWithCloud("")
}

// RunWithCloud boots the TUI with a --cloud flag value folded into the
// resolution chain: flag beats LAZYCLOUD_CLOUD beats config beats gcp.
// A bad flag or env name fails boot with a message naming its source.
func RunWithCloud(cloudFlag string) error {
	if err := checkNestedExecution(); err != nil {
		return err
	}
	resolved, err := resolveActiveCloud(cloudFlag)
	if err != nil {
		return err
	}
	tview.Borders.HorizontalFocus = tview.Borders.Horizontal
	tview.Borders.VerticalFocus = tview.Borders.Vertical
	tview.Borders.TopLeftFocus = tview.Borders.TopLeft
	tview.Borders.TopRightFocus = tview.Borders.TopRight
	tview.Borders.BottomLeftFocus = tview.Borders.BottomLeft
	tview.Borders.BottomRightFocus = tview.Borders.BottomRight

	appState.CmdMode = modeCmd
	appState.ViewKind = viewProjects

	a, cleanup, err := bootApp(resolved)
	if err != nil {
		return err
	}
	defer cleanup()
	a.cloudFlag = cloudFlag

	// Signals that kill the process by default (terminal close, kill, pane
	// destroy) skip tcell's teardown, leaving the terminal in raw mode with
	// the theme's colors still applied. Route them through Stop() so the
	// event loop unwinds and the screen reset runs. Ctrl-C never arrives
	// here: raw mode turns it into a key event the input capture already
	// quits on.
	stopOnSignal(a.tapp)

	return a.runUI()
}

// stopOnSignal forwards terminate-style signals to the app's quit path.
// The handler only trips Stop, which is idempotent, so a second signal
// during shutdown changes nothing. SIGINT is excluded on purpose: in raw
// mode it is delivered as a key event, and a non-raw leftover (Suspend)
// must keep Ctrl-C working as the input capture expects.
func stopOnSignal(tapp *tview.Application) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-ch
		tapp.Stop()
	}()
}

// bootApp builds the app: cache, logger, config, widgets and layout.
// The cloud is already resolved when it runs, so the cache and the
// fetcher seams come from the same provider entry and never mix. The
// returned cleanup closes the cache and log; the caller runs it after
// the UI loop ends. Split from Run so tests can boot the same app and
// drive the loop against a simulation screen.
func bootApp(resolved cloud.Resolved) (*app, func(), error) {
	if resolved.Provider.NewCache == nil {
		return nil, nil, fmt.Errorf("cloud %s has no cache", resolved.Provider.Name)
	}
	cache, err := resolved.Provider.NewCache()
	if err != nil {
		return nil, nil, fmt.Errorf("opening cache: %w", err)
	}
	if err := cache.SeedViewUpdates(viewKindNames()); err != nil {
		cache.Close()
		return nil, nil, fmt.Errorf("seeding view updates: %w", err)
	}
	bindCloudSeams(resolved.Provider)
	// The active cloud belongs to the boot, not the caller: tests boot
	// directly and every view guard reads appState.Cloud.
	appState.Cloud = resolved.Provider.Name

	logger, err := providers.NewLogger()
	if err != nil {
		cache.Close()
		return nil, nil, fmt.Errorf("opening log file: %w", err)
	}

	cleanup := func() {
		cache.Close()
		logger.Close()
	}

	config, err := providers.LoadConfig(defaultThemeConfig(), defaultShortcutConfig(), defaultAutoUpdateConfig(), defaultInfobarConfig(), defaultInfoConfig(), defaultGraphConfig())
	if err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("loading config: %w", err)
	}
	applyShortcutConfig(config.Shortcuts)
	setConfiguredThemes(config)
	applyAutoUpdateConfig(config.AutoUpdate)
	infobarEnabled = config.Infobar.ShowShortcuts
	infobarSortOrder = config.Infobar.SortOrder
	infoColumnBorders = config.Info.ColumnBorders
	graphColorsEnabled = config.Graph.Colors

	lastProject, err := providers.LoadLastProject()
	if err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("loading last project: %w", err)
	}
	if lastProject.ProjectID != "" {
		appState.ProjectID = lastProject.ProjectID
		appState.Name = lastProject.Name
		appState.ProjectNumber = lastProject.ProjectNumber
	}

	tapp := newTApp()

	a := &app{
		tapp:             tapp,
		cmd:              tview.NewInputField(),
		info:             newInfoPanel(),
		summary:          newSummaryPanel(),
		status:           tview.NewTextView().SetDynamicColors(true).SetTextColor(theme.statusTextColor()),
		pages:            tview.NewPages(),
		infobar:          newInfobarPanel(),
		cache:            cache,
		logger:           logger,
		autoFetched:      map[string]bool{},
		staleAutoRefresh: config.AutoUpdate.Enabled,
	}

	a.info.SetBorder(true)
	a.installLoadingDraw()

	helpTextView := newHelpTextView()
	helpOverlay, helpRow := newHelpOverlay(helpTextView)
	a.helpText = helpTextView
	a.helpRow = helpRow
	a.helpColumn = helpOverlay

	a.shortcutsSummary = newShortcutsSummaryPanel()

	a.buildMainLayout(helpOverlay)

	a.cmd.SetDoneFunc(a.done)
	a.cmd.SetChangedFunc(a.changed)
	a.cmd.SetFieldStyle(tcell.StyleDefault.Foreground(tview.Styles.PrimaryTextColor).Background(tview.Styles.PrimitiveBackgroundColor))
	a.cmd.SetFocusFunc(func() {
		a.cmdFocused = true
		a.mainView.ResizeItem(a.cmd, 3, 1)
	})
	a.cmd.SetBlurFunc(func() {
		a.cmdFocused = false
		a.mainView.ResizeItem(a.cmd, 0, 0)
	})

	a.info.SetSelectedFunc(a.selected)

	renderSummary(a.summary)
	a.setView(viewProjects)

	tapp.SetRoot(a.pages, true)
	tapp.SetInputCapture(a.inputCapture)
	tapp.SetFocus(a.info)

	return a, cleanup, nil
}

// runUI marks the app live and enters the event loop. The before-draw hook
// records the screen so panel sizing can read terminal dimensions, and
// refills the infobar whenever the width it was fitted for changes — the
// startup render runs before the loop, with the screen still unknown, and
// terminal resizes change the fitting budget.
func (a *app) runUI() error {
	a.tapp.SetBeforeDrawFunc(func(screen tcell.Screen) bool {
		a.uiMu.Lock()
		a.screen = screen
		a.uiMu.Unlock()
		w, _ := screen.Size()
		if w != a.infobarRenderedWidth {
			a.refreshInfobar()
		}
		// The graph is rendered for a concrete width, so a resize while it
		// is open must re-render the art and the footer for the new size.
		// The hook runs inside Application.draw, which already holds the UI
		// lock. The re-render path therefore only refreshes widget content
		// and leaves page stack and focus alone.
		if front, _ := a.pages.GetFrontPage(); front == "relations" && w != a.graphRenderedWidth {
			a.rerenderRelationsGraph()
		}
		return false
	})
	// The first draw is the earliest point where the real terminal size is
	// known; the infobar renders with a placeholder width before that, so
	// refit it once the actual width exists.
	a.tapp.SetAfterDrawFunc(func(screen tcell.Screen) {
		a.refreshInfobar()
		a.tapp.SetAfterDrawFunc(nil)
	})

	a.uiRunning.Store(true)
	err := a.tapp.Run()
	// Back to inline mode once the loop is gone, so a late queued callback
	// cannot block forever on a dead event loop.
	a.uiRunning.Store(false)
	return err
}
