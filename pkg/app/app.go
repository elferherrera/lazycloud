package app

import (
	"fmt"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/elferherrera/lazycloud/pkg/cloud"
	"github.com/elferherrera/lazycloud/pkg/providers"
)

type app struct {
	tapp *tview.Application
	// cloudFlag holds the --cloud value Run received, so :cloud can
	// report the flag as the active source and honor it if the user
	// re-resolves.
	cloudFlag string
	// cloudSwitched records that a :cloud switch ran this session, so
	// the listing names the session instead of the boot resolution.
	cloudSwitched        bool
	uiMu                 sync.Mutex
	loadMu               sync.Mutex
	bg                   sync.WaitGroup
	cmd                  *tview.InputField
	info                 *tview.Table
	summary              *tview.TextView
	status               *tview.TextView
	pages                *tview.Pages
	infobar              *tview.TextView
	mainView             *tview.Flex
	rootView             *tview.Flex
	cache                *providers.Cache
	logger               *providers.Logger
	shortcuts            *tview.Table
	shortcutsSummary     *tview.Table
	helpText             *tview.TextView
	helpRow              *tview.Flex
	helpColumn           *tview.Flex
	screen               tcell.Screen
	uiRunning            atomic.Bool
	infobarRenderedWidth int

	viewHeaders      []string
	allRows          [][]string
	filterBase       [][]string
	visibleRows      [][]string
	rowResources     []any
	savedFilter      string
	filterStashed    bool
	autoFetched      map[string]bool
	staleAutoRefresh bool

	searchIndex       *searchIndex
	searchQuery       string
	searchHits        []searchEntry
	searchInput       *tview.InputField
	searchResults     *tview.Table
	searchPanel       *tview.Flex
	searchColumn      *tview.Flex
	searchGroupRows   []searchGroupRow
	searchRowGroups   []int
	searchRowProjects []string
	searchPanelFocus  bool
	searchOpen        atomic.Bool
	cmdFocused        bool
	statusShowing     bool
	loading           *panelLoading

	settingsForm   *tview.Form
	settingsRow    *tview.Flex
	settingsColumn *tview.Flex
	// settingsPanel is the panel body the settings row centers, kept for
	// the small-screen height clamp.
	settingsPanel tview.Primitive
	settingsOpen  atomic.Bool

	// cloudList is the picker's list, kept so tests can drive its
	// selection without a live screen.
	cloudList *tview.List

	// relations graph page state: the focus node the art is centered on,
	// the edges touching it (resolver order, stable) and the selected
	// edge the footer names. graphMode keeps the G vs f depth across jumps.
	graphFocus   providers.ResourceRef
	graphEdges   []providers.Relation
	graphEdgeIdx int
	graphMode    string
	// graphRenderedWidth is the terminal width the current art was
	// rendered for; a resize past it re-renders the page.
	graphRenderedWidth int
	// graphHistory records every Space jump so Backspace can walk back.
	graphHistory    []providers.ResourceRef
	relationsArt    *tview.TextView
	relationsFooter *tview.TextView
	// relationsPageView is the full-screen Flex built once and reused
	// for every focus change, since the page is removed on Esc.
	relationsPageView tview.Primitive
}

func newSummaryPanel() *tview.TextView {
	return tview.NewTextView().
		SetDynamicColors(true).
		SetTextColor(theme.summaryTextColor()).
		SetText(theme.summaryLabelTag() + "No selection")
}

func newShortcutsSummaryPanel() *tview.Table {
	table := tview.NewTable().SetBorders(false).SetSelectable(false, false)
	populateShortcutsSummaryPanel(table)
	return table
}

func populateShortcutsSummaryPanel(table *tview.Table) {
	var numeric []shortcut
	for _, s := range shortcuts {
		if s.key >= '0' && s.key <= '9' {
			numeric = append(numeric, s)
		}
	}
	rows := (len(numeric) + 2) / 3
	table.Clear()
	for i, s := range numeric {
		row, col := i%rows, (i/rows)*2
		table.SetCell(row, col, tview.NewTableCell(string(s.key)).
			SetTextColor(theme.shortcutLabelColor()).
			SetAttributes(tcell.AttrBold))
		table.SetCell(row, col+1, tview.NewTableCell(strings.TrimPrefix(s.desc, "show ")).
			SetExpansion(1).
			SetTextColor(theme.shortcutTextColor()))
	}
}

var infoColumnBorders = true

func infoSeparator(on bool) rune {
	if on {
		return '│'
	}
	return ' '
}

func (a *app) setInfoColumnBorders(on bool) {
	infoColumnBorders = on
	if a.info != nil {
		a.info.SetSeparator(infoSeparator(on))
	}
}

func newInfoPanel() *tview.Table {
	return tview.NewTable().
		SetBorders(false).
		SetSelectable(true, false).
		SetSeparator(infoSeparator(infoColumnBorders)).
		SetSelectedStyle(tcell.StyleDefault.
			Foreground(theme.activeRowTextColor()).
			Background(theme.activeRowBackgroundColor()))
}

func populateInfoPanel(table *tview.Table, headers []string, rows [][]string) {
	table.Clear()
	for col, header := range headers {
		table.SetCell(0, col, tview.NewTableCell(header).
			SetTextColor(tview.Styles.SecondaryTextColor).
			SetSelectable(false).
			SetExpansion(1).
			SetAttributes(tcell.AttrBold))
	}
	for row, r := range rows {
		for col, val := range r {
			table.SetCell(row+1, col, tview.NewTableCell(val))
		}
	}
	table.Select(1, 0).SetFixed(1, 0)
}

func (a *app) statusText(text string) {
	// Any terminal status (error, success, or the empty reset) means the
	// fetch it belonged to is over, so the panel's clock stops too.
	a.stopLoading()
	a.status.SetText(text)
	a.statusShowing = strings.HasPrefix(text, "[red]") || strings.HasPrefix(text, "[green]")
	a.updateStatusHeight()
}

func (a *app) statusInfo(text string) {
	a.statusText(theme.statusLabelTag() + text + "[-]")
}

// statusProgress reports an in-flight update (fetching, refreshing) or any
// other notice that must stay on screen, so the status row stays visible
// for its duration; statusInfo alone leaves the row collapsed.
func (a *app) statusProgress(text string) {
	a.statusInfo(text)
	a.statusShowing = true
	a.updateStatusHeight()
	a.startLoading(loadingMessage(text))
}

// updateStatusHeight keeps the status row collapsed except while the current
// status is an error, a success, or an update notice — errors and successes
// stay hardcoded [red]/[green], so statusText classifies by prefix.
func (a *app) updateStatusHeight() {
	if a.rootView == nil {
		return
	}
	height := 0
	if a.statusShowing {
		height = 1
	}
	a.rootView.ResizeItem(a.status, height, height)
}

func (a *app) reportError(view, projectID, message string, err error) {
	if a.logger != nil {
		a.logger.Error(view, projectID, message+": "+err.Error())
	}
	a.queueUpdateDraw(func() {
		a.summary.SetText("[red]" + message + ": [-]" + err.Error())
		a.statusText("[red]" + message + "[-]")
	})
}

func (a *app) updateInfoTitle() {
	a.info.SetTitle(fmt.Sprintf(" %s (%d) ", views[appState.ViewKind].title, len(a.visibleRows)))
}

func (a *app) applyFilter() {
	includes, excludes := splitFilterQuery(strings.ToLower(a.cmd.GetText()))
	samples := views[appState.ViewKind].samples
	includeTerms := make([]filterTerm, 0, len(includes))
	for _, include := range includes {
		includeTerms = append(includeTerms, parseFilterTerm(include, samples))
	}
	excludeTerms := make([]filterTerm, len(excludes))
	for i, exclude := range excludes {
		excludeTerms[i] = parseFilterTerm(exclude, samples)
	}
	var resources []any
	if hasDetailTerm(includeTerms...) || hasDetailTerm(excludeTerms...) {
		resources = a.resolveRowResources()
	}
	filtered := make([][]string, 0, len(a.filterBase))
	for i, r := range a.filterBase {
		var res any
		if resources != nil && i < len(resources) {
			res = resources[i]
		}
		if rowMatches(r, res, includeTerms, excludeTerms) {
			filtered = append(filtered, r)
		}
	}
	a.visibleRows = filtered
	populateInfoPanel(a.info, a.viewHeaders, filtered)
	a.updateInfoTitle()
}

func (a *app) resolveRowResources() []any {
	if a.rowResources != nil {
		return a.rowResources
	}
	def := views[appState.ViewKind]
	resources := make([]any, len(a.filterBase))
	if def.resource != nil {
		for i, row := range a.filterBase {
			if res, err := def.resource(a, row); err == nil {
				resources[i] = res
			}
		}
	}
	a.rowResources = resources
	return resources
}

func (a *app) setFilterBase(rows [][]string) {
	a.filterBase = rows
	a.rowResources = nil
}

func splitFilterQuery(query string) ([]string, []string) {
	includesPart := query
	var excludeParts []string
	if strings.Contains(query, "- ") {
		parts := strings.Split(query, "- ")
		includesPart = parts[0]
		for _, part := range parts[1:] {
			if term := strings.TrimSpace(part); term != "" {
				excludeParts = append(excludeParts, term)
			}
		}
	}
	includes := make([]string, 0, 1)
	for _, part := range strings.Split(includesPart, "+ ") {
		if term := strings.TrimSpace(part); term != "" {
			includes = append(includes, term)
		}
	}
	return includes, excludeParts
}

func (a *app) refreshShortcuts() {
	a.helpText.SetText(helpText())
}

func (a *app) applyThemeToWidgets() {
	if a.cmd == nil || a.info == nil {
		// Widget-less apps appear in tests that exercise settings logic
		// without a full UI; there is nothing to restyle.
		return
	}
	if a.helpText != nil {
		a.helpText.SetBorderColor(theme.borderColor())
		a.helpText.SetTitleColor(theme.titleColor())
	}
	a.cmd.SetFieldStyle(tcell.StyleDefault.Foreground(tview.Styles.PrimaryTextColor).Background(tview.Styles.PrimitiveBackgroundColor))
	a.cmd.SetBorderColor(theme.borderColor())
	a.info.SetSelectedStyle(tcell.StyleDefault.
		Foreground(theme.activeRowTextColor()).
		Background(theme.activeRowBackgroundColor()))
	a.info.SetBorderColor(theme.borderColor())
	a.info.SetTitleColor(theme.titleColor())
	if a.searchInput != nil {
		a.searchInput.SetFieldStyle(tcell.StyleDefault.Foreground(tview.Styles.PrimaryTextColor).Background(tview.Styles.PrimitiveBackgroundColor))
		a.searchResults.SetTitleColor(theme.titleColor())
		a.searchResults.SetSeparator('│')
		a.updateFocusStyles()
	}
	a.summary.SetTextColor(theme.summaryTextColor())
	a.status.SetTextColor(theme.statusTextColor())
	renderSummary(a.summary)
	a.refreshShortcuts()
	a.refreshInfobar()
	populateShortcutsSummaryPanel(a.shortcutsSummary)
	a.applyFilter()
}

// setView guards GCP-only kinds on other clouds: their fetchers sit
// outside the registry's Fetchers struct, so a foreign cache would
// feed them rows for the wrong cloud. The yellow notice stays up
// until the next status reset, and the view kind stays untouched.
func (a *app) setViewGuard(kind viewKind) bool {
	if cloudSupported(kind) {
		return true
	}
	a.statusSticky(fmt.Sprintf("[yellow]%s view is gcp-only, switch with :cloud %s[-]", views[kind].title, cloud.GCP))
	return false
}

func (a *app) setView(kind viewKind) {
	if !a.setViewGuard(kind) {
		a.cmd.SetText("")
		return
	}
	def := views[kind]
	rows, err := def.load(a)
	if err != nil {
		a.statusText("[red]Failed to load view: [-]" + err.Error())
		a.cmd.SetText("")
		return
	}
	if kind != appState.ViewKind {
		appState.PrevViewKind = appState.ViewKind
	}
	appState.ViewKind = kind
	a.clearFilterStash()
	a.statusText("")
	a.refreshShortcuts()
	a.refreshInfobar()
	a.viewHeaders = def.headers
	a.allRows = rows
	a.setFilterBase(rows)
	a.cmd.SetText("")
	a.applyFilter()
	if !a.autoFetchIfEmpty(kind, def, rows) {
		a.autoRefreshStale(kind, def)
	}
}

var staleViewAfter = 60 * time.Minute

func defaultAutoUpdateConfig() providers.AutoUpdate {
	return providers.AutoUpdate{Enabled: true, ThresholdInMinutes: 60}
}

func defaultInfobarConfig() providers.Infobar {
	return providers.Infobar{ShowShortcuts: true, SortOrder: providers.InfobarSortCurrent}
}

func defaultInfoConfig() providers.Info {
	return providers.Info{ColumnBorders: true}
}

func defaultGraphConfig() providers.Graph {
	return providers.Graph{Colors: true}
}

func applyAutoUpdateConfig(autoUpdate providers.AutoUpdate) {
	threshold := autoUpdate.ThresholdInMinutes
	if threshold <= 0 {
		threshold = 60
	}
	staleViewAfter = time.Duration(threshold) * time.Minute
}

func viewUpdateProject(kind viewKind) string {
	switch kind {
	case viewWorkloads, viewNodePools:
		return appState.ClusterProject
	case viewDNSRecords:
		return appState.ZoneProject
	case viewBucketIAM:
		return appState.BucketProject
	}
	return appState.ProjectID
}

func viewUpdateStale(updatedAt string) bool {
	if updatedAt == "" {
		return true
	}
	t, err := time.Parse(time.RFC3339, updatedAt)
	if err != nil {
		return true
	}
	return time.Since(t) > staleViewAfter
}

func viewRefreshesProject(kind viewKind) bool {
	return slices.Contains(projectViewKinds, kind) ||
		kind == viewWorkloads || kind == viewNodePools || kind == viewDNSRecords || kind == viewBucketIAM
}

func (a *app) autoRefreshStale(kind viewKind, def viewDef) {
	if !a.staleAutoRefresh || def.refresh == nil {
		return
	}
	if !viewRefreshesProject(kind) {
		return
	}
	projectID := viewUpdateProject(kind)
	if projectID == "" {
		return
	}
	updatedAt, err := a.cache.GetViewUpdate(string(kind), projectID)
	if err != nil || !viewUpdateStale(updatedAt) {
		return
	}
	a.markAutoFetched(autoFetchKey(kind, autoFetchScope(kind)))
	def.refresh(a)
}

func autoFetchKey(kind viewKind, scope string) string {
	return string(kind) + "/" + scope
}

func autoFetchScope(kind viewKind) string {
	switch {
	case kind == viewWorkloads || kind == viewNodePools:
		return appState.ClusterProject + "/" + appState.Cluster
	case kind == viewDNSRecords:
		return appState.ZoneProject + "/" + appState.Zone
	case kind == viewBucketIAM:
		return appState.BucketProject + "/" + appState.Bucket
	case slices.Contains(projectViewKinds, kind):
		return appState.ProjectID
	}
	return ""
}

func (a *app) markAutoFetched(key string) {
	if a.autoFetched != nil {
		a.autoFetched[key] = true
	}
}

func (a *app) markViewAutoFetched(kind viewKind) {
	a.markAutoFetched(autoFetchKey(kind, autoFetchScope(kind)))
}

func (a *app) markViewUpdated(kind viewKind, projectID string) {
	if err := a.cache.SaveViewUpdate(string(kind), projectID); err != nil {
		a.reportError(string(kind), projectID, "Failed to record view update", err)
	}
	if a.searchIndex != nil {
		a.searchIndex.invalidate(searchIndexedKind(kind))
		if a.searchOpen.Load() {
			a.ensureSearchIndex(false)
		}
	}
}

func (a *app) autoFetchIfEmpty(kind viewKind, def viewDef, rows [][]string) bool {
	if a.autoFetched == nil || len(rows) > 0 || def.refresh == nil {
		return false
	}
	key := autoFetchKey(kind, autoFetchScope(kind))
	if a.autoFetched[key] {
		return false
	}
	a.autoFetched[key] = true
	def.refresh(a)
	return true
}

func (a *app) enterFilterMode() {
	a.statusInfo("filter mode (Tab cycles details, '+ x' requires x, '- x' excludes x)")
}

func (a *app) exitFilterMode() {
	appState.CmdMode = modeCmd
	a.setFilterBase(a.allRows)
	a.statusText("")
}

func (a *app) changed(text string) {
	if appState.CmdMode == modeFilter {
		a.applyFilter()
		a.refreshInfobar()
		return
	}
	if a.cmdFocused {
		a.refreshInfobar()
	}
}

func overlayHeight(lines, screenHeight int) int {
	height := lines + 2
	if screenHeight > 0 && height > screenHeight-2 {
		height = screenHeight - 2
	}
	if height < 3 {
		height = 3
	}
	return height
}

func overlayWidth(screenWidth int) int {
	width := 80
	if screenWidth > 0 && width > screenWidth-2 {
		width = screenWidth - 2
	}
	if width < 10 {
		width = 10
	}
	return width
}

func artOverlayWidth(content string, screenWidth int) int {
	width := 0
	for _, line := range strings.Split(strings.TrimRight(content, "\n"), "\n") {
		if n := utf8.RuneCountInString(line); n > width {
			width = n
		}
	}
	width += 2
	if screenWidth > 0 && width > screenWidth-2 {
		width = screenWidth - 2
	}
	if width < 10 {
		width = 10
	}
	return width
}

func (a *app) centeredOverlay(item tview.Primitive, contentLines, width int) *tview.Flex {
	screenWidth, screenHeight := 0, 0
	if a.screen != nil {
		screenWidth, screenHeight = a.screen.Size()
	}
	height := overlayHeight(contentLines, screenHeight)
	if screenWidth > 0 && width > screenWidth-2 {
		width = screenWidth - 2
	}
	if width < 10 {
		width = 10
	}
	return tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(item, height, 1, true).
			AddItem(nil, 0, 1, false), width, 1, true).
		AddItem(nil, 0, 1, false)
}

func (a *app) newOverlay(title, content string) (*tview.Flex, *tview.TextView) {
	text := tview.NewTextView().SetDynamicColors(true).SetTextColor(theme.detailTextColor()).SetText(content)
	text.SetBorder(true).SetTitle(title)
	lines := strings.Count(text.GetText(true), "\n")
	screenWidth, screenHeight := 0, 0
	if a.screen != nil {
		screenWidth, screenHeight = a.screen.Size()
	}
	height := overlayHeight(lines, screenHeight)
	width := overlayWidth(screenWidth)
	overlay := tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(text, height, 1, true).
			AddItem(nil, 0, 1, false), width, 1, true).
		AddItem(nil, 0, 1, false)
	return overlay, text
}

func (a *app) newArtOverlay(title, content string) (*tview.Flex, *tview.TextView) {
	text := tview.NewTextView().SetWrap(false).SetText(content)
	text.SetBorder(true).SetTitle(title)
	lines := strings.Count(content, "\n")
	screenWidth, screenHeight := 0, 0
	if a.screen != nil {
		screenWidth, screenHeight = a.screen.Size()
	}
	height := overlayHeight(lines, screenHeight)
	width := artOverlayWidth(content, screenWidth)
	overlay := tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(text, height, 1, true).
			AddItem(nil, 0, 1, false), width, 1, true).
		AddItem(nil, 0, 1, false)
	return overlay, text
}

func (a *app) selected(row, col int) {
	if def := views[appState.ViewKind]; def.selectRow != nil {
		def.selectRow(a, row, col)
	}
}

func copyToClipboard(text string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("pbcopy")
	case "linux":
		if _, err := exec.LookPath("wl-copy"); err == nil {
			c = exec.Command("wl-copy")
		} else {
			c = exec.Command("xclip", "-selection", "clipboard")
		}
	default:
		return fmt.Errorf("unsupported platform: %s", runtime.GOOS)
	}
	c.Stdin = strings.NewReader(text)
	return c.Run()
}

func openBrowser(url string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", url).Start()
	case "linux":
		return exec.Command("xdg-open", url).Start()
	default:
		return fmt.Errorf("unsupported platform: %s", runtime.GOOS)
	}
}
