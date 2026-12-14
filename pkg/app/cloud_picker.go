package app

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/elferherrera/lazycloud/pkg/cloud"
)

// cloudPickerPage is the Pages name of the cloud picker overlay, the
// same convention as the settings, pods and relations pages.
const cloudPickerPage = "clouds"

// activeCloudSource names where the active cloud came from. A :cloud
// switch is the session's truth: after one, the picker marks the
// session, not the flag/env/config chain that picked the boot cloud.
func (a *app) activeCloudSource() (cloud.Source, error) {
	if a.cloudSwitched {
		return "session", nil
	}
	resolved, err := resolveActiveCloud(a.cloudFlag)
	if err != nil {
		return "", err
	}
	return resolved.Source, nil
}

// cloudPickerRow is one row of the picker: the cloud name, the active
// marker with its source, and the cache db the cloud would use.
type cloudPickerRow struct {
	name   string
	marker string
	cache  string
}

// cloudPickerRows builds the rows fresh on every call, so a reopen
// after a switch reflects the new active cloud and its source instead
// of stale rows captured at build time.
func (a *app) cloudPickerRows() ([]cloudPickerRow, error) {
	active := appState.Cloud
	if active == "" {
		active = cloud.GCP
	}
	var source cloud.Source
	s, err := a.activeCloudSource()
	if err != nil {
		return nil, err
	}
	source = s
	rows := make([]cloudPickerRow, 0, len(cloud.Names()))
	for _, name := range cloud.Names() {
		row := cloudPickerRow{name: name}
		// tview reads bracketed words like [gcp] as color tags, so the
		// marker uses parentheses, same as the old status-line listing.
		if name == active {
			row.marker = fmt.Sprintf("(active, from %s)", source)
		}
		p, err := cloudGet(name)
		if err != nil {
			return nil, err
		}
		path, err := cloud.CacheFilePath(p)
		if err != nil {
			return nil, err
		}
		row.cache = cachePathLabel(path)
		rows = append(rows, row)
	}
	return rows, nil
}

// cachePathLabel shortens the cache db path for display. The absolute
// path is three quarters of the overlay width and pushes the list into
// horizontal scrolling, while the directory is the same for every
// cloud, so only the home prefix is folded.
func cachePathLabel(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if strings.HasPrefix(path, home+string(os.PathSeparator)) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}

// cloudPickerWidth sizes the overlay to the widest row, hint included.
// Rows carry the folded cache path, so this measures what is drawn
// rather than an absolute path that would push the panel past the
// terminal edge.
func cloudPickerWidth(rows []cloudPickerRow, hint string) int {
	width := utf8.RuneCountInString(hint)
	for _, row := range rows {
		main := utf8.RuneCountInString(row.name)
		if row.marker != "" {
			main += 1 + utf8.RuneCountInString(row.marker)
		}
		if main > width {
			width = main
		}
		if n := utf8.RuneCountInString(row.cache); n > width {
			width = n
		}
	}
	return width + 4
}

// openCloudPicker shows the cloud picker overlay: one row per
// registered cloud with the active marker and the cache file path, a
// hint line under it naming the keys and the resolution order. The
// rows are built on every open, so the picker always shows the
// current session state. Enter runs the existing switchCloud (cache
// swap, seam rebind, view reset, persistence, status all come from
// there), Esc closes without switching.
func (a *app) openCloudPicker() {
	rows, err := a.cloudPickerRows()
	if err != nil {
		a.statusText(fmt.Sprintf("[red]%v[-]", err))
		return
	}
	active := appState.Cloud
	if active == "" {
		active = cloud.GCP
	}
	names := make([]string, len(rows))
	// Wrap stays off: a picker with two rows that wraps makes down and
	// up look like the selection never moved.
	list := tview.NewList().ShowSecondaryText(true).SetWrapAround(false)
	list.SetBorder(true).SetTitle(" clouds ")
	a.cloudList = list
	for i, row := range rows {
		names[i] = row.name
		main := row.name
		if row.marker != "" {
			main += " " + row.marker
		}
		list.AddItem(main, row.cache, 0, nil)
	}
	list.SetSelectedFunc(func(i int, _, _ string, _ rune) {
		a.closeCloudPicker()
		if names[i] == active {
			a.statusSticky(fmt.Sprintf("[yellow]%s is already active[-]", names[i]))
			return
		}
		a.switchCloud(names[i])
	})
	// j/k mirror Up/Down for vim habits, same as the pod picker.
	list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyRune {
			switch event.Rune() {
			case 'j':
				return tcell.NewEventKey(tcell.KeyDown, 0, tcell.ModNone)
			case 'k':
				return tcell.NewEventKey(tcell.KeyUp, 0, tcell.ModNone)
			}
		}
		return event
	})
	hint := fmt.Sprintf(" enter switch   esc close   flag > %s > config > %s", cloud.EnvCloud, cloud.GCP)
	hintText := tview.NewTextView().
		SetDynamicColors(true).
		SetTextAlign(tview.AlignCenter).
		SetText("[::d]" + hint)
	panel := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(list, 2*len(rows)+2, 1, true).
		AddItem(hintText, 1, 1, false)
	a.pages.RemovePage(cloudPickerPage)
	a.pages.AddPage(cloudPickerPage, a.centeredOverlay(panel, 2*len(rows)+3, cloudPickerWidth(rows, hint)), true, true)
	a.tapp.SetFocus(list)
}

// closeCloudPicker dismisses the picker and hands focus back to the
// main view, the same restore the settings and pods overlays do.
func (a *app) closeCloudPicker() {
	a.pages.RemovePage(cloudPickerPage)
	a.tapp.SetFocus(a.info)
}

// cloudPickerOpen reports whether the picker is the front page, for
// tests that assert the overlay lifecycle without a live screen.
func (a *app) cloudPickerOpen() bool {
	name, _ := a.pages.GetFrontPage()
	return name == cloudPickerPage
}

// pickerRowText renders a row the way the list shows it, so tests can
// assert content without scraping widget internals.
func pickerRowText(row cloudPickerRow) string {
	if row.marker == "" {
		return row.name
	}
	return strings.TrimSpace(row.name + " " + row.marker)
}
