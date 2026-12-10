package services

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"bbrew/internal/config"
	"bbrew/internal/models"
	"bbrew/internal/ui"
	"bbrew/internal/ui/components"
)

// Help screen sections, in display order.
const (
	sectionFilters   = "FILTERS"
	sectionBrewfile  = "BREWFILE"
	sectionView      = "VIEW"
	sectionSelection = "SELECTION"
)

// InputAction represents a user action that can be triggered by a key event.
type InputAction struct {
	Key     tcell.Key
	Rune    rune
	Name    string
	KeySlug string // how the key is shown in the help screen
	Section string // help screen section
	Action  func()
}

// matches reports whether the event triggers this action.
func (a *InputAction) matches(event *tcell.EventKey) bool {
	if a.Key == tcell.KeyRune {
		// Shift is implied by the rune itself; Alt/Ctrl make it a different key.
		return event.Key() == tcell.KeyRune && event.Rune() == a.Rune &&
			event.Modifiers()&(tcell.ModAlt|tcell.ModCtrl) == 0
	}
	return event.Key() == a.Key
}

// InputServiceInterface defines the interface for handling user input actions.
type InputServiceInterface interface {
	HandleKeyEventInput(event *tcell.EventKey) *tcell.EventKey
	EnableBrewfileMode()
	// RefreshFilterLabel updates the search label and panel title for the
	// active filter.
	RefreshFilterLabel()
}

// InputService implements the InputServiceInterface and handles key events for the application.
type InputService struct {
	appService     *AppService
	layout         ui.LayoutInterface
	brewService    BrewServiceInterface
	flatpakService FlatpakServiceInterface
	keyActions     []*InputAction
	quitArmedAt    time.Time // first quit press while a command was running
	// overlayCapture, when set, sees keys first while an overlay that needs
	// them (the options panel) is open. closeOverlay clears it.
	overlayCapture func(event *tcell.EventKey) *tcell.EventKey

	// Actions for each key input
	ActionSearch        *InputAction
	ActionGoMenu        *InputAction
	ActionMenu          *InputAction
	ActionFilterPicker  *InputAction
	ActionSort          *InputAction
	ActionInstallAll    *InputAction
	ActionRemoveAll     *InputAction
	ActionToggleBorders *InputAction
	ActionToggleDetails *InputAction
	ActionToggleLog     *InputAction
	ActionNextPanel     *InputAction
	ActionPrevPanel     *InputAction
	ActionShowDetails   *InputAction
	ActionHelp          *InputAction
	ActionOptions       *InputAction
	ActionBack          *InputAction
	ActionToggleSelect  *InputAction
	ActionSelectMenu    *InputAction
	ActionQuit          *InputAction
}

var NewInputService = func(appService *AppService, brewService BrewServiceInterface, flatpakService FlatpakServiceInterface) InputServiceInterface {
	s := &InputService{
		appService:     appService,
		layout:         appService.GetLayout(),
		brewService:    brewService,
		flatpakService: flatpakService,
	}

	// Initialize actions with key bindings and handlers
	s.ActionSearch = &InputAction{
		Key: tcell.KeyRune, Rune: '/', KeySlug: "/", Name: "Focus search",
		Action: s.handleSearchFieldEvent,
	}
	s.ActionGoMenu = &InputAction{
		Key: tcell.KeyRune, Rune: 'g', Action: s.handleGoMenuEvent,
	}
	s.ActionMenu = &InputAction{
		Key: tcell.KeyRune, Rune: 'a', Action: s.handleActionMenuEvent,
	}
	s.ActionFilterPicker = &InputAction{
		Key: tcell.KeyRune, Rune: 'f', KeySlug: "f", Name: "Filter picker", Section: sectionFilters,
		Action: s.handleFilterPickerEvent,
	}
	s.ActionSort = &InputAction{
		Key: tcell.KeyRune, Rune: 's', KeySlug: "s", Name: "Cycle sort (name, downloads, rank, size)", Section: sectionFilters,
		Action: s.handleSortEvent,
	}
	s.ActionInstallAll = &InputAction{
		Key: tcell.KeyCtrlA, KeySlug: "Ctrl+A", Name: "Install all from Brewfile", Section: sectionBrewfile,
		Action: func() {
			if !s.busy() {
				s.handleInstallAllPackagesEvent()
			}
		},
	}
	s.ActionRemoveAll = &InputAction{
		Key: tcell.KeyCtrlR, KeySlug: "Ctrl+R", Name: "Remove all from Brewfile", Section: sectionBrewfile,
		Action: func() {
			if !s.busy() {
				s.handleRemoveAllPackagesEvent()
			}
		},
	}
	s.ActionToggleBorders = &InputAction{
		Key: tcell.KeyRune, Rune: 'b', KeySlug: "b", Name: "Toggle borders", Section: sectionView,
		Action: s.handleToggleBordersEvent,
	}
	s.ActionToggleDetails = &InputAction{
		Key: tcell.KeyRune, Rune: 'D', KeySlug: "D", Name: "Toggle details panel", Section: sectionView,
		Action: s.layout.ToggleDetails,
	}
	s.ActionToggleLog = &InputAction{
		Key: tcell.KeyRune, Rune: 'L', KeySlug: "L", Name: "Toggle the Log panel", Section: sectionView,
		Action: s.toggleLog,
	}
	s.ActionNextPanel = &InputAction{
		Key: tcell.KeyTab, Action: func() { s.cyclePanel(1) },
	}
	s.ActionPrevPanel = &InputAction{
		Key: tcell.KeyBacktab, Action: func() { s.cyclePanel(-1) },
	}
	s.ActionShowDetails = &InputAction{
		Key: tcell.KeyEnter, Action: s.handleShowDetails,
	}
	s.ActionHelp = &InputAction{
		Key: tcell.KeyRune, Rune: '?', Action: s.handleHelpEvent,
	}
	s.ActionOptions = &InputAction{
		Key: tcell.KeyRune, Rune: 'o', KeySlug: "o", Name: "Options (settings file)", Section: sectionView,
		Action: s.handleOptionsEvent,
	}
	s.ActionToggleSelect = &InputAction{
		Key: tcell.KeyRune, Rune: ' ', KeySlug: "Space", Name: "Select or unselect, then move down", Section: sectionSelection,
		Action: s.toggleSelectedRow,
	}
	s.ActionSelectMenu = &InputAction{
		Key: tcell.KeyRune, Rune: 'v', Action: s.handleSelectMenuEvent,
	}
	s.ActionBack = &InputAction{
		Key: tcell.KeyEsc, Action: s.handleBack,
	}
	s.ActionQuit = &InputAction{
		Key: tcell.KeyRune, Rune: 'q', Action: s.handleQuitEvent,
	}

	// InstallAll/RemoveAll are added in Brewfile mode
	s.keyActions = []*InputAction{
		s.ActionSearch, s.ActionGoMenu, s.ActionMenu, s.ActionFilterPicker, s.ActionSort,

		s.ActionToggleBorders, s.ActionToggleDetails, s.ActionToggleLog, s.ActionOptions, s.ActionNextPanel, s.ActionPrevPanel,
		s.ActionShowDetails, s.ActionHelp, s.ActionToggleSelect, s.ActionSelectMenu, s.ActionBack, s.ActionQuit,
	}

	return s
}

// outputWriter returns a thread-safe writer that streams to the output panel.
func (s *InputService) outputWriter() io.Writer {
	return ui.NewThreadSafeWriter(s.appService.app, s.layout.GetOutput().View())
}

// EnableBrewfileMode enables Brewfile mode, adding Install All and Remove All actions
func (s *InputService) EnableBrewfileMode() {
	s.keyActions = append(s.keyActions, s.ActionInstallAll, s.ActionRemoveAll)
}

// panels returns the focusable main panels in Tab order.
func (s *InputService) panels() []tview.Primitive {
	panels := []tview.Primitive{s.layout.GetTable().View()}
	if s.layout.DetailsVisible() {
		panels = append(panels, s.layout.GetDetails().View())
	}
	if s.layout.LogVisible() {
		panels = append(panels, s.layout.GetOutput().View())
	}
	return panels
}

// focusedPanel returns the index of the focused main panel, or -1 when focus
// is elsewhere (search field, modal, help, picker).
func (s *InputService) focusedPanel() int {
	focus := s.appService.GetApp().GetFocus()
	for i, p := range s.panels() {
		if p == focus {
			return i
		}
	}
	return -1
}

// cyclePanel moves focus to the next (dir=1) or previous (dir=-1) panel.
func (s *InputService) cyclePanel(dir int) {
	panels := s.panels()
	i := max(s.focusedPanel(), 0)
	next := (i + dir + len(panels)) % len(panels)
	s.appService.GetApp().SetFocus(panels[next])
}

// HandleKeyEventInput processes key events and triggers the corresponding actions.
func (s *InputService) HandleKeyEventInput(event *tcell.EventKey) *tcell.EventKey {
	// Q and Ctrl+C quit from anywhere (in the search field and the options
	// panel, Q is just text).
	if event.Key() == tcell.KeyCtrlC ||
		(event.Key() == tcell.KeyRune && event.Rune() == 'Q' &&
			!s.layout.GetSearch().Field().HasFocus() && s.overlayCapture == nil) {
		s.handleQuitEvent()
		return nil
	}

	// The details panel or Log may have been hidden while focused.
	if (!s.layout.DetailsVisible() && s.layout.GetDetails().View().HasFocus()) ||
		(!s.layout.LogVisible() && s.layout.GetOutput().View().HasFocus()) {
		s.appService.GetApp().SetFocus(s.layout.GetTable().View())
	}

	panel := s.focusedPanel()
	if panel < 0 && s.overlayCapture != nil {
		return s.overlayCapture(event)
	}
	if panel < 0 {
		// The search field, modals, help and pickers handle their own keys;
		// Esc closes overlays.
		if event.Key() == tcell.KeyEsc && !s.layout.GetSearch().Field().HasFocus() {
			s.closeOverlay()
			return nil
		}
		return event
	}

	// Alt+Up/Down grow and shrink the Log from any panel.
	if event.Modifiers()&tcell.ModAlt != 0 && (event.Key() == tcell.KeyUp || event.Key() == tcell.KeyDown) {
		if event.Key() == tcell.KeyUp {
			s.layout.ResizeLog(1)
		} else {
			s.layout.ResizeLog(-1)
		}
		return nil
	}

	if translated, handled := s.handleNavigation(event, s.panels()[panel]); handled {
		return translated
	}

	for _, input := range s.keyActions {
		if input.matches(event) && input.Action != nil {
			input.Action()
			return nil
		}
	}

	return event
}

// handleNavigation implements vim and emacs style movement on top of what
// tview provides (arrows, j/k, g/G, Home/End, PgUp/PgDn, Ctrl+F/B). It returns
// the event to pass on and whether it handled the key.
func (s *InputService) handleNavigation(event *tcell.EventKey, focus tview.Primitive) (*tcell.EventKey, bool) {
	key := func(k tcell.Key) (*tcell.EventKey, bool) {
		return tcell.NewEventKey(k, 0, tcell.ModNone), true
	}

	switch event.Key() {
	case tcell.KeyCtrlN:
		return key(tcell.KeyDown)
	case tcell.KeyCtrlP:
		return key(tcell.KeyUp)
	case tcell.KeyCtrlV:
		return key(tcell.KeyPgDn)
	case tcell.KeyCtrlD:
		s.scrollHalfPage(focus, 1)
		return nil, true
	case tcell.KeyCtrlU:
		s.scrollHalfPage(focus, -1)
		return nil, true
	case tcell.KeyRune:
		if event.Modifiers()&tcell.ModAlt != 0 {
			switch event.Rune() {
			case '<':
				return key(tcell.KeyHome)
			case '>':
				return key(tcell.KeyEnd)
			case 'v':
				return key(tcell.KeyPgUp)
			}
		}
	}
	return event, false
}

// scrollHalfPage moves the table selection or scrolls a text panel by half
// its height.
func (s *InputService) scrollHalfPage(focus tview.Primitive, dir int) {
	switch p := focus.(type) {
	case *tview.Table:
		_, _, _, height := p.GetInnerRect()
		step := max((height-1)/2, 1) // minus the fixed header row
		row, _ := p.GetSelection()
		last := p.GetRowCount() - 1
		if last < 1 {
			return
		}
		p.Select(min(max(row+dir*step, 1), last), 0)
	case *tview.TextView:
		_, _, _, height := p.GetInnerRect()
		step := max(height/2, 1)
		row, col := p.GetScrollOffset()
		p.ScrollTo(max(row+dir*step, 0), col)
	}
}

// handleShowDetails focuses the details panel, or shows the details in a
// popup when the panel is hidden on a narrow screen.
func (s *InputService) handleShowDetails() {
	if s.focusedPanel() != 0 {
		return // only from the table
	}
	if s.layout.DetailsVisible() {
		s.appService.GetApp().SetFocus(s.layout.GetDetails().View())
		return
	}

	row, _ := s.layout.GetTable().View().GetSelection()
	if row <= 0 || row-1 >= len(*s.appService.filteredPackages) {
		return
	}

	text := tview.NewTextView().
		SetDynamicColors(true).
		SetScrollable(true).
		SetText(s.layout.GetDetails().View().GetText(false))
	text.SetBorder(true).
		SetBorderPadding(0, 0, 1, 1).
		SetTitle(" Details ").
		SetTitleAlign(tview.AlignLeft)

	// Enter, q or Esc close; everything else (j/k, g/G, arrows) scrolls.
	text.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch {
		case event.Key() == tcell.KeyEnter, event.Key() == tcell.KeyRune && event.Rune() == 'q':
			s.closeOverlay()
			return nil
		case event.Key() == tcell.KeyCtrlN:
			return tcell.NewEventKey(tcell.KeyDown, 0, tcell.ModNone)
		case event.Key() == tcell.KeyCtrlP:
			return tcell.NewEventKey(tcell.KeyUp, 0, tcell.ModNone)
		}
		return event
	})

	popup := tview.NewFlex().
		AddItem(nil, 1, 0, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 1, 0, false).
			AddItem(text, 0, 1, true).
			AddItem(nil, 1, 0, false),
			0, 1, true).
		AddItem(nil, 1, 0, false)

	pages := tview.NewPages().
		AddPage("main", s.layout.Root(), true, true).
		AddPage("details", popup, true, true)
	s.appService.GetApp().SetRoot(pages, true)
}

// closeOverlay returns from a modal, help or picker to the main layout.
func (s *InputService) closeOverlay() {
	s.overlayCapture = nil
	s.appService.GetApp().SetRoot(s.layout.Root(), true)
	s.appService.GetApp().SetFocus(s.layout.GetTable().View())
}

// handleBack is called on Esc: from a side panel go back to the table, from
// the table quit.
func (s *InputService) handleBack() {
	if s.focusedPanel() == 0 && (s.clearSelection() || s.clearRelationFilter()) {
		return
	}
	if s.focusedPanel() > 0 {
		s.appService.GetApp().SetFocus(s.layout.GetTable().View())
		return
	}
	s.handleQuitEvent()
}

// handleSearchFieldEvent is called when the user presses the search key (/).
func (s *InputService) handleSearchFieldEvent() {
	s.appService.GetApp().SetFocus(s.layout.GetSearch().Field())
}

// quitConfirmWindow is how long a second quit press has to stop a running
// command and quit.
const quitConfirmWindow = 3 * time.Second

// handleQuitEvent quits (q, Q, Ctrl+C, Esc from the table). If a command is
// still running, the first press only warns; a second press within
// quitConfirmWindow stops the command and quits, and its log is printed to
// the terminal afterwards.
func (s *InputService) handleQuitEvent() {
	commands := RunningCommands()
	if len(commands) == 0 {
		s.appService.GetApp().Stop()
		return
	}

	if time.Since(s.quitArmedAt) > quitConfirmWindow {
		s.quitArmedAt = time.Now()
		s.layout.GetNotifier().ShowError(fmt.Sprintf(
			"%q is still running. Press Q again to stop it and quit.", commands[0]))
		return
	}

	// Keep what the command printed so far, to show after the TUI is gone.
	s.appService.exitLog = fmt.Sprintf("Stopped: %s\n\n%s",
		strings.Join(commands, "\n"), s.layout.GetOutput().View().GetText(true))
	app := s.appService.GetApp()
	go func() {
		StopRunningCommands(5 * time.Second)
		app.Stop()
	}()
}

// toggleLog hides or shows the Log. Hiding it while it has focus returns
// focus to the table.
func (s *InputService) toggleLog() {
	if s.layout.LogVisible() && s.layout.GetOutput().View().HasFocus() {
		s.appService.GetApp().SetFocus(s.layout.GetTable().View())
	}
	s.layout.ToggleLog()
}

// helpSections builds the help screen content from the key bindings.
func (s *InputService) helpSections() []components.HelpSection {
	sections := []components.HelpSection{
		{Title: "NAVIGATION", Keys: []components.HelpKey{
			{Keys: "↑/↓, j/k, Ctrl+N/P", Description: "Move down/up"},
			{Keys: "gg/G, Home/End", Description: "Go to top/bottom"},
			{Keys: "Alt+< / Alt+>", Description: "Go to top/bottom"},
			{Keys: "←/→, h/l", Description: "Scroll columns (Type and Name stay)"},
			{Keys: "Ctrl+D/U", Description: "Half page down/up"},
			{Keys: "Ctrl+F/B, PgDn/PgUp", Description: "Page down/up"},
			{Keys: "Ctrl+V / Alt+V", Description: "Page down/up"},
			{Keys: "Tab / Shift+Tab", Description: "Next/previous panel"},
			{Keys: "Alt+↑ / Alt+↓", Description: "Grow/shrink the Log"},
			{Keys: "Enter", Description: "Show details (popup when hidden)"},
			{Keys: "/", Description: "Focus search"},
			{Keys: "Esc", Description: "Back to table, clear gd/gu, or quit"},
			{Keys: "q", Description: "Quit"},
			{Keys: "Q, Ctrl+C", Description: "Quit from anywhere"},
			{Keys: "?", Description: "This help"},
		}},
	}

	sections = append(sections, s.goMenuHelp(), s.actionMenuHelp(), s.selectMenuHelp())

	for _, title := range []string{sectionFilters, sectionSelection, sectionBrewfile, sectionView} {
		section := components.HelpSection{Title: title}
		for _, a := range s.keyActions {
			if a.Section == title {
				section.Keys = append(section.Keys, components.HelpKey{Keys: a.KeySlug, Description: a.Name})
			}
		}
		if len(section.Keys) > 0 {
			sections = append(sections, section)
		}
	}
	return sections
}

// handleHelpEvent shows the help screen with all keyboard shortcuts.
func (s *InputService) handleHelpEvent() {
	helpPages, text := s.layout.GetHelpScreen().Build(s.layout.Root(), s.helpSections(), s.layout.Width()-2, s.layout.Height()-2)

	// Scroll keys scroll the help; any other key closes it.
	text.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyUp, tcell.KeyDown, tcell.KeyPgUp, tcell.KeyPgDn, tcell.KeyHome, tcell.KeyEnd,
			tcell.KeyCtrlF, tcell.KeyCtrlB:
			return event
		case tcell.KeyCtrlN:
			return tcell.NewEventKey(tcell.KeyDown, 0, tcell.ModNone)
		case tcell.KeyCtrlP:
			return tcell.NewEventKey(tcell.KeyUp, 0, tcell.ModNone)
		case tcell.KeyCtrlD:
			return tcell.NewEventKey(tcell.KeyPgDn, 0, tcell.ModNone)
		case tcell.KeyCtrlU:
			return tcell.NewEventKey(tcell.KeyPgUp, 0, tcell.ModNone)
		case tcell.KeyRune:
			switch event.Rune() {
			case 'j', 'k', 'g', 'G':
				return event
			}
		}
		s.closeOverlay()
		return nil
	})

	s.appService.GetApp().SetRoot(helpPages, true)
}

// applyFilter refreshes the search label and results after a filter change.
func (s *InputService) applyFilter() {
	s.updateFilterUI()
	s.appService.search(s.layout.GetSearch().Field().GetText(), true)
}

func (s *InputService) RefreshFilterLabel() { s.updateFilterUI() }

// updateFilterUI updates the search label based on the current filter state.
func (s *InputService) updateFilterUI() {
	if r := s.appService.relation; r != nil {
		s.layout.GetSearch().Field().SetLabel(tview.Escape("Search (" + r.title + "): "))
		s.layout.SetPackagesTitle(r.title)
		return
	}

	label := s.appService.activeFilter.Label()
	switch {
	case s.appService.IsBrewfileMode() && label != "":
		label = "Brewfile - " + label
	case s.appService.IsBrewfileMode():
		label = "Brewfile"
	case label == "":
		label = "All"
	}
	s.layout.GetSearch().Field().SetLabel(tview.Escape("Search (" + label + "): "))
	title := s.appService.activeFilter.Title()
	if s.appService.activeFilter.Has(StatusNew) {
		if t := defaultNewTracker.caughtUp(); !t.IsZero() {
			title += " since " + t.Format("2 Jan")
		}
	}
	s.layout.SetPackagesTitle(title)
}

// handleFilterPickerEvent shows a picker to stack status filters
// (installed, outdated, leaves, new, deprecated, other OS) and pick a kind filter
// (formulae, casks).
func (s *InputService) handleFilterPickerEvent() {
	// The picker takes over from a dependency filter.
	s.clearRelationFilter()

	type option struct {
		label    string
		shortcut rune
		active   func() bool
		implied  func() bool // shown dimmed: in effect because of another filter
		toggle   func()
	}
	never := func() bool { return false }
	filter := &s.appService.activeFilter
	options := []option{
		{"None", 'n', func() bool { return filter.IsNone() }, never, func() { *filter = PackageFilter{} }},
	}
	status := func(label string, key rune, st StatusFilter, implied func() bool) {
		options = append(options, option{label, key,
			func() bool { return filter.Has(st) }, implied, func() { filter.ToggleStatus(st) }})
	}
	status("Installed", 'i', StatusInstalled, func() bool { return filter.InstalledImplied() })
	status("Outdated", 'o', StatusOutdated, never)
	status("Leaves", 'l', StatusLeaves, never)
	status("New (recently added)", 'w', StatusNew, never)
	status("Deprecated / disabled", 'd', StatusDeprecated, never)
	status("Other OS only", 'p', StatusOtherOS, never)
	options = append(options,
		option{"Formulae", 'f', func() bool { return filter.Kind == KindFormulae }, never, func() { filter.ToggleKind(KindFormulae) }},
		option{"Casks", 'c', func() bool { return filter.Kind == KindCasks }, never, func() { filter.ToggleKind(KindCasks) }},
	)

	// List rows: the options, with separators after None and before
	// Formulae (status filters in between, kind filters after).
	const separator = -1
	rows := []int{0, separator, 1, 2, 3, 4, 5, 6, separator, 7, 8} // option index per row
	keys := make([]rune, len(rows))
	for r, o := range rows {
		if o != separator {
			keys[r] = options[o].shortcut
		}
	}

	var list *tview.List
	refresh := func() {
		for r, o := range rows {
			if o == separator {
				list.SetItemText(r, "[::d]────────────────────[::-]", "")
				continue
			}
			opt := options[o]
			switch {
			case opt.implied():
				// Dimmed, so it reads as in effect but not set on its own.
				format := "[::d]◌ %c %s (implied)[::-]"
				if s.appService.noColor {
					format = "◌ (%c) %s (implied)"
				}
				list.SetItemText(r, fmt.Sprintf(format, opt.shortcut, tview.Escape(opt.label)), "")
			case opt.active():
				list.SetItemText(r, "● "+s.menuLabel(opt.shortcut, opt.label), "")
			default:
				list.SetItemText(r, "○ "+s.menuLabel(opt.shortcut, opt.label), "")
			}
		}
	}
	// Toggling keeps the picker open, so filters can be combined.
	toggle := func(r int) {
		if rows[r] == separator {
			return
		}
		options[rows[r]].toggle()
		refresh()
		s.applyFilter()
		s.rememberFilter()
	}
	list = s.newMenuList(" Filter (Esc to close) ", keys, toggle)
	for r := range rows {
		list.AddItem("", "", 0, func() { toggle(r) })
	}
	refresh()

	// Skip separators, continuing in the direction the cursor moved.
	prev := 0
	list.SetChangedFunc(func(r int, _, _ string, _ rune) {
		if rows[r] == separator {
			dir := 1
			if r < prev {
				dir = -1
			}
			prev = r + dir
			list.SetCurrentItem(r + dir)
			return
		}
		prev = r
	})

	s.showOverlay("filter", list, 36)
}

// handleSortEvent cycles through sort modes (None → Downloads → Name).
func (s *InputService) handleSortEvent() {
	newSort := s.appService.CycleSortMode()
	s.layout.GetNotifier().ShowSuccess(fmt.Sprintf("Sort: %s", newSort))
}

// handleExportEvent exports installed packages to the configured Brewfile.
// With a selection, only the selected installed formulae and casks are
// written.
func (s *InputService) handleExportEvent() {
	var path string
	var err error
	if sel := s.appService.selectedPackages(); len(sel) > 0 {
		path, err = exportBrewfile(sel)
	} else {
		path, err = s.appService.ExportBrewfile()
	}
	if err != nil {
		s.layout.GetNotifier().ShowError(fmt.Sprintf("Export failed: %v", err))
		return
	}
	s.layout.GetNotifier().ShowSuccess(fmt.Sprintf("Exported to %s", path))
}

// handleVulnScanEvent scans the selected package for known vulnerabilities using brew vulns.
func (s *InputService) handleVulnScanEvent() {
	if !s.appService.vulnsService.IsAvailable() {
		s.layout.GetNotifier().ShowError(errVulnsUnavailable.Error())
		return
	}

	row, _ := s.layout.GetTable().View().GetSelection()
	if row <= 0 || row-1 >= len(*s.appService.filteredPackages) {
		return
	}

	info := (*s.appService.filteredPackages)[row-1]
	if info.Type != models.PackageTypeFormula {
		// brew vulns scans formulae only (not casks, Flatpak or App Store apps).
		s.layout.GetNotifier().ShowWarning("Vulnerability scan is only available for formulae")
		return
	}

	s.layout.GetOutput().Clear()
	go func() {
		s.appService.app.QueueUpdateDraw(func() {
			s.layout.GetNotifier().ShowWarning(fmt.Sprintf("Scanning %s for vulnerabilities...", info.Name))
		})

		vulns, err := s.appService.vulnsService.ScanPackage(info.Name, s.outputWriter())

		s.appService.app.QueueUpdateDraw(func() {
			if err != nil {
				s.layout.GetNotifier().ShowError(fmt.Sprintf("Vuln scan failed: %v", err))
				return
			}

			if len(vulns) == 0 {
				s.layout.GetNotifier().ShowSuccess(fmt.Sprintf("%s: no vulnerabilities found", info.Name))
			} else {
				s.layout.GetNotifier().ShowError(fmt.Sprintf("%s: %d vulnerabilit%s found", info.Name, len(vulns), pluralY(len(vulns))))
			}

			// Refresh details panel with newly cached vulnerability data
			cachedVulns, _ := s.appService.vulnsService.GetCachedVulns(info.Name)
			s.layout.GetDetails().SetContent(&info, cachedVulns)
		})
	}()
}

// showModal displays a modal dialog with the specified text and confirmation/cancellation actions.
// This is used for actions like installing, removing, or updating packages, invoking user confirmation.
func (s *InputService) showModal(text string, confirmFunc func(), cancelFunc func()) {
	modal := s.layout.GetModal().Build(text, confirmFunc, cancelFunc)
	s.appService.app.SetRoot(modal, true)
}

// showNotice shows text with only a Cancel button.
func (s *InputService) showNotice(text string) {
	modal := s.layout.GetModal().BuildNotice(text, s.closeModal)
	s.appService.app.SetRoot(modal, true)
}

// confirmDanger is confirmAction for an action that is hard to undo: the
// confirm button says label and is shown in the error colour.
func (s *InputService) confirmDanger(text, label string, fn func()) {
	if !config.Get().Actions.Confirm {
		fn()
		return
	}
	modal := s.layout.GetModal().BuildDanger(text, label, fn, s.closeModal)
	s.appService.app.SetRoot(modal, true)
}

// confirmAction asks before running fn, unless actions.confirm is off.
func (s *InputService) confirmAction(text string, fn func()) {
	if !config.Get().Actions.Confirm {
		fn()
		return
	}
	s.showModal(text, fn, s.closeModal)
}

// confirmRelease asks before running fn on pkg. When pkg's version was
// published within release_age.recent_hours it always asks, with a warning
// and the anyway question; otherwise it asks unless actions.confirm is off.
func (s *InputService) confirmRelease(pkg models.Package, text, anyway string, fn func()) {
	if pkg.Type != models.PackageTypeFormula && pkg.Type != models.PackageTypeCask {
		s.confirmAction(text, fn)
		return
	}
	s.withRecentReleases([]models.Package{pkg}, func(recent []models.Package) {
		if len(recent) > 0 {
			s.showModal(s.recentWarning(recent)+"\n\n"+anyway, fn, s.closeModal)
			return
		}
		s.confirmAction(text, fn)
	})
}

// closeModal closes the currently displayed modal dialog and returns focus to the main table view.
func (s *InputService) closeModal() {
	s.closeOverlay()
}

// handleInstallPackageEvent is called when the user presses the installation key (i).
func (s *InputService) handleInstallPackageEvent() {
	row, _ := s.layout.GetTable().View().GetSelection()
	if row > 0 && row-1 < len(*s.appService.filteredPackages) {
		info := (*s.appService.filteredPackages)[row-1]
		s.confirmRelease(info,
			fmt.Sprintf("Are you sure you want to install the package: %s?", info.Label()),
			"Install anyway?",
			func() {
				s.closeModal()
				s.layout.GetOutput().Clear()
				go func() {
					s.appService.app.QueueUpdateDraw(func() {
						s.layout.GetNotifier().ShowWarning(fmt.Sprintf("Installing %s...", info.Label()))
					})
					var err error
					switch info.Type {
					case models.PackageTypeFlatpak:
						err = s.flatpakService.InstallPackage(info, s.outputWriter())
					case models.PackageTypeMas:
						err = s.appService.masService.InstallApp(info, s.outputWriter())
					default:
						err = s.brewService.InstallPackage(info, s.outputWriter())
					}

					s.appService.app.QueueUpdateDraw(func() {
						if err != nil {
							s.layout.GetNotifier().ShowError(fmt.Sprintf("Failed to install %s", info.Label()))
							return
						}
						s.layout.GetNotifier().ShowSuccess(fmt.Sprintf("Installed %s", info.Label()))
					})
					if err == nil {
						s.appService.forceRefreshResults()
					}
				}()
			})
	}
}

// handleRemovePackageEvent is called when the user presses the removal key (r).
func (s *InputService) handleRemovePackageEvent() {
	row, _ := s.layout.GetTable().View().GetSelection()
	if row > 0 && row-1 < len(*s.appService.filteredPackages) {
		info := (*s.appService.filteredPackages)[row-1]
		s.confirmDanger(
			fmt.Sprintf("Are you sure you want to remove (uninstall) the package: %s?", info.Label()), "Uninstall",
			func() {
				s.closeModal()
				s.layout.GetOutput().Clear()
				go func() {
					s.appService.app.QueueUpdateDraw(func() {
						s.layout.GetNotifier().ShowWarning(fmt.Sprintf("Removing %s...", info.Label()))
					})
					var err error
					switch info.Type {
					case models.PackageTypeFlatpak:
						err = s.flatpakService.RemovePackage(info, s.outputWriter())
					case models.PackageTypeMas:
						err = s.appService.masService.RemoveApp(info, s.outputWriter())
					default:
						err = s.brewService.RemovePackage(info, s.outputWriter())
					}

					s.appService.app.QueueUpdateDraw(func() {
						if err != nil {
							s.layout.GetNotifier().ShowError(fmt.Sprintf("Failed to remove %s: may need sudo in terminal", info.Label()))
							return
						}
						s.layout.GetNotifier().ShowSuccess(fmt.Sprintf("Removed %s", info.Label()))
					})
					if err == nil {
						s.appService.forceRefreshResults()
					}
				}()
			})
	}
}

// handleUpdatePackageEvent is called when the user presses the update key (u).
func (s *InputService) handleUpdatePackageEvent() {
	row, _ := s.layout.GetTable().View().GetSelection()
	if row > 0 && row-1 < len(*s.appService.filteredPackages) {
		info := (*s.appService.filteredPackages)[row-1]
		s.confirmRelease(info,
			fmt.Sprintf("Are you sure you want to update the package: %s?", info.Label()),
			"Update anyway?",
			func() {
				s.closeModal()
				s.layout.GetOutput().Clear()
				go func() {
					s.appService.app.QueueUpdateDraw(func() {
						s.layout.GetNotifier().ShowWarning(fmt.Sprintf("Updating %s...", info.Label()))
					})
					var err error
					switch info.Type {
					case models.PackageTypeFlatpak:
						err = s.flatpakService.UpdatePackage(info, s.outputWriter())
					case models.PackageTypeMas:
						// MAS apps are updated through the App Store; no CLI update supported
						err = nil
					default:
						err = s.brewService.UpdatePackage(info, s.outputWriter())
					}

					s.appService.app.QueueUpdateDraw(func() {
						if err != nil {
							s.layout.GetNotifier().ShowError(fmt.Sprintf("Failed to update %s", info.Label()))
							return
						}
						s.layout.GetNotifier().ShowSuccess(fmt.Sprintf("Updated %s", info.Label()))
					})
					if err == nil {
						s.appService.forceRefreshResults()
					}
				}()
			})
	}
}

// handleUpdateAllPackagesEvent is called when the user presses the update all key (U).
// Versions published within release_age.recent_hours are listed in the
// confirmation, and left out when release_age.hold_in_update_all is set.
func (s *InputService) handleUpdateAllPackagesEvent() {
	cfg := config.Get()
	outdated := s.appService.outdatedPackages(cfg.Actions.Greedy)
	s.withRecentReleases(outdated, func(recent []models.Package) {
		hold := cfg.ReleaseAge.HoldInUpdateAll && len(recent) > 0
		var upgrade []models.Package // nil: plain `brew upgrade`
		if hold {
			held := make(map[string]bool)
			for _, p := range recent {
				held[string(p.Type)+":"+p.Name] = true
			}
			for _, p := range outdated {
				if !held[string(p.Type)+":"+p.Name] {
					upgrade = append(upgrade, p)
				}
			}
			if len(upgrade) == 0 && !s.flatpakService.IsFlatpakInstalled() {
				s.layout.GetNotifier().ShowWarning(fmt.Sprintf(
					"Nothing to update: all %d outdated packages are recent and held back", len(recent)))
				return
			}
		}

		run := func() { s.runUpdateAll(hold, upgrade) }
		switch {
		case hold:
			s.showModal(fmt.Sprintf("Update all outdated packages except %d held back?\n\n%s",
				len(recent), s.recentWarning(recent)), run, s.closeModal)
		case len(recent) > 0:
			s.showModal(s.recentWarning(recent)+"\n\nUpdate all anyway?", run, s.closeModal)
		default:
			s.confirmAction("Are you sure you want to update all Packages?", run)
		}
	})
}

// runUpdateAll upgrades all outdated packages, or only those in upgrade
// when hold is set, then the Flatpak packages.
func (s *InputService) runUpdateAll(hold bool, upgrade []models.Package) {
	s.closeModal()
	s.layout.GetOutput().Clear()
	go func() {
		s.appService.app.QueueUpdateDraw(func() {
			s.layout.GetNotifier().ShowWarning("Updating all Homebrew packages...")
		})
		var err error
		switch {
		case !hold:
			err = s.brewService.UpdateAllPackages(s.outputWriter())
		case len(upgrade) > 0:
			err = s.brewService.UpgradePackages(upgrade, s.outputWriter())
		}
		if err != nil {
			s.appService.app.QueueUpdateDraw(func() {
				s.layout.GetNotifier().ShowError("Failed to update Homebrew packages")
			})
			return
		}

		if s.flatpakService.IsFlatpakInstalled() {
			s.appService.app.QueueUpdateDraw(func() {
				s.layout.GetNotifier().ShowWarning("Updating all Flatpak packages...")
			})
			if err := s.flatpakService.UpdateAllPackages(s.outputWriter()); err != nil {
				s.appService.app.QueueUpdateDraw(func() {
					s.layout.GetNotifier().ShowError("Failed to update Flatpak packages")
				})
				return
			}
		}

		s.appService.app.QueueUpdateDraw(func() {
			s.layout.GetNotifier().ShowSuccess("Updated all Packages")
		})
		s.appService.forceRefreshResults()
	}()
}

// batchOperation defines the configuration for a batch package operation.
type batchOperation struct {
	actionVerb    string // "Installing" or "Removing"
	actionTag     string // "INSTALL" or "REMOVE"
	skipCondition func(pkg models.Package) bool
	skipReason    string
	execute       func(pkg models.Package) error
}

// handleBatchPackageOperation processes multiple packages with progress notifications.
func (s *InputService) handleBatchPackageOperation(op batchOperation) {
	if !s.appService.IsBrewfileMode() {
		return
	}

	packages := *s.appService.GetBrewfilePackages()
	if len(packages) == 0 {
		s.layout.GetNotifier().ShowError("No packages found in Brewfile")
		return
	}

	// Count relevant packages
	actionable := 0
	for _, pkg := range packages {
		if !op.skipCondition(pkg) {
			actionable++
		}
	}

	if actionable == 0 {
		s.layout.GetNotifier().ShowWarning(fmt.Sprintf("No packages to process (%s)", op.skipReason))
		return
	}

	message := fmt.Sprintf("%s all packages from Brewfile?\n\nTotal: %d packages\nTo process: %d",
		op.actionVerb, len(packages), actionable)

	confirm := s.showModal
	if op.actionTag == "REMOVE" {
		confirm = func(text string, fn, cancel func()) {
			s.appService.app.SetRoot(s.layout.GetModal().BuildDanger(text, "Uninstall", fn, cancel), true)
		}
	}
	confirm(message, func() {
		s.closeModal()
		s.layout.GetOutput().Clear()
		go func() {
			current := 0
			total := len(packages)

			for _, pkg := range packages {
				current++
				pkgName := pkg.Name // Capture for closures

				if op.skipCondition(pkg) {
					s.appService.app.QueueUpdateDraw(func() {
						s.layout.GetNotifier().ShowWarning(fmt.Sprintf("[%d/%d] Skipping %s (%s)", current, total, pkgName, op.skipReason))
						fmt.Fprintf(s.layout.GetOutput().View(), "[SKIP] %s (%s)\n", pkgName, op.skipReason)
					})
					continue
				}

				s.appService.app.QueueUpdateDraw(func() {
					s.layout.GetNotifier().ShowWarning(fmt.Sprintf("[%d/%d] %s %s...", current, total, op.actionVerb, pkgName))
					fmt.Fprintf(s.layout.GetOutput().View(), "\n[%s] %s %s...\n", op.actionTag, op.actionVerb, pkgName)
				})

				if err := op.execute(pkg); err != nil {
					s.appService.app.QueueUpdateDraw(func() {
						s.layout.GetNotifier().ShowError(fmt.Sprintf("[%d/%d] Failed to process %s", current, total, pkgName))
						fmt.Fprintf(s.layout.GetOutput().View(), "[ERROR] Failed to process %s: %v\n", pkgName, err)
					})
					continue
				}

				s.appService.app.QueueUpdateDraw(func() {
					fmt.Fprintf(s.layout.GetOutput().View(), "[SUCCESS] %s processed successfully\n", pkgName)
				})
			}

			s.appService.app.QueueUpdateDraw(func() {
				s.layout.GetNotifier().ShowSuccess(fmt.Sprintf("Completed! Processed %d packages", total))
			})
			s.appService.forceRefreshResults()
		}()
	}, s.closeModal)
}

// handleInstallAllPackagesEvent is called when the user presses the install all key (Ctrl+A).
func (s *InputService) handleInstallAllPackagesEvent() {
	s.handleBatchPackageOperation(batchOperation{
		actionVerb:    "Installing",
		actionTag:     "INSTALL",
		skipCondition: func(pkg models.Package) bool { return pkg.LocallyInstalled },
		skipReason:    "already installed",
		execute: func(pkg models.Package) error {
			switch pkg.Type {
			case models.PackageTypeFlatpak:
				return s.flatpakService.InstallPackage(pkg, s.outputWriter())
			case models.PackageTypeMas:
				return s.appService.masService.InstallApp(pkg, s.outputWriter())
			default:
				return s.brewService.InstallPackage(pkg, s.outputWriter())
			}
		},
	})
}

// handleRemoveAllPackagesEvent is called when the user presses the remove all key (Ctrl+R).
func (s *InputService) handleRemoveAllPackagesEvent() {
	s.handleBatchPackageOperation(batchOperation{
		actionVerb:    "Removing",
		actionTag:     "REMOVE",
		skipCondition: func(pkg models.Package) bool { return !pkg.LocallyInstalled },
		skipReason:    "not installed",
		execute: func(pkg models.Package) error {
			switch pkg.Type {
			case models.PackageTypeFlatpak:
				return s.flatpakService.RemovePackage(pkg, s.outputWriter())
			case models.PackageTypeMas:
				return s.appService.masService.RemoveApp(pkg, s.outputWriter())
			default:
				return s.brewService.RemovePackage(pkg, s.outputWriter())
			}
		},
	})
}

// handleToggleBordersEvent toggles the borders (b) and saves the choice.
func (s *InputService) handleToggleBordersEvent() {
	s.layout.ToggleBorders()
	s.saveSetting(func(c *config.Config) { c.View.Borders = !c.View.Borders })
}

// rememberFilter saves the filter picker's choice when view.remember_filter
// is on. Dependency filters (gd, gu) and the search are never saved.
func (s *InputService) rememberFilter() {
	if !config.Get().View.RememberFilter {
		return
	}
	status, kind := s.appService.activeFilter.configValues()
	s.saveSetting(func(c *config.Config) { c.View.Filter, c.View.Kind = status, kind })
}

// saveSetting changes the settings in effect and writes them to the settings
// file, reporting only a failure.
func (s *InputService) saveSetting(change func(c *config.Config)) {
	c := config.Get()
	change(&c)
	config.Set(c)
	if err := config.Save(config.Path(), config.Get()); err != nil {
		s.layout.GetNotifier().ShowError(fmt.Sprintf("Could not save settings: %v", err))
	}
}
