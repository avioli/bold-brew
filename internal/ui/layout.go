package ui

import (
	"bbrew/internal/ui/components"
	"bbrew/internal/ui/theme"
	"fmt"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// Screen width breakpoints, from widest to narrowest. At or below each width
// the layout gives up a little more decoration. The table's columns are
// fitted to the table's own width (see components.Table).
const (
	CompactPadWidth  = 120 // shrink frame padding, short counter label
	NoBordersWidth   = 90  // drop the outer and row borders
	HideDetailsWidth = 80  // hide the details panel
)

const (
	widePadding    = 3
	compactPadding = 1
	outputHeight   = 5 // default Log height
	minLogHeight   = 2
	minMainHeight  = 6 // rows kept for the search line and package table
)

type LayoutInterface interface {
	Setup()
	Root() tview.Primitive

	// Resize adapts the layout to the screen size. Cheap to call on every draw.
	Resize(width, height int)
	// ToggleBorders hides or shows the borders (they are also hidden
	// automatically on narrow screens).
	ToggleBorders()
	// ToggleDetails hides or shows the details panel (it is also hidden
	// automatically on narrow screens).
	ToggleDetails()
	// ToggleLog hides or shows the Log panel; ShowLog shows it.
	ToggleLog()
	ShowLog()
	// ResizeLog grows (delta > 0) or shrinks the Log when it is visible.
	ResizeLog(delta int)
	// ApplyPrefs sets whether borders, the details panel and the Log are
	// shown, and the Log height.
	ApplyPrefs(borders, details, log bool, logHeight int)
	LogVisible() bool
	// DetailsVisible reports whether the details panel is shown.
	DetailsVisible() bool
	// SetPackagesTitle sets the title of the package panel, e.g. "Installed Casks".
	SetPackagesTitle(title string)
	// SetSelectedCount shows "(n selected)" after the package panel title.
	SetSelectedCount(n int)
	Width() int
	Height() int

	GetSearch() *components.Search
	GetTable() *components.Table
	GetDetails() *components.Details
	GetOutput() *components.Output
	GetLegend() *components.Legend
	SetActivity(text string)
	GetNotifier() *components.Notifier
	GetModal() *components.Modal
	GetHelpScreen() *components.HelpScreen
}

// Panel titles drawn on the outer border.
const (
	titlePackagesDefault = "Formulas & Casks"
	titleDetails         = "Details"
	titleOutput          = "Log"
)

// titledGrid draws panel titles onto the grid's borders after the grid itself.
type titledGrid struct {
	*tview.Grid
	layout *Layout
}

func (g *titledGrid) Draw(screen tcell.Screen) {
	g.Grid.Draw(screen)
	g.layout.drawTitles(screen)
}

type Layout struct {
	grid        *titledGrid
	leftColumn  *tview.Flex
	mainContent *tview.Flex
	filtersArea *tview.Frame
	tableFrame  *tview.Frame

	search     *components.Search
	table      *components.Table
	details    *components.Details
	output     *components.Output
	legend     *components.Legend
	notifier   *components.Notifier
	modal      *components.Modal
	helpScreen *components.HelpScreen

	width, height int
	bordersHidden bool // user preference
	detailsHidden bool // user preference
	logHidden     bool
	logHeight     int
	statusRow     *tview.Flex
	bordersShown  bool // current state
	detailsShown  bool
	packagesTitle string
	selectedCount int
	dirty         bool
	theme         *theme.Theme
}

func NewLayout(t *theme.Theme) LayoutInterface {
	l := &Layout{
		theme:         t,
		search:        components.NewSearch(t),
		table:         components.NewTable(t),
		details:       components.NewDetails(t),
		output:        components.NewOutput(t),
		legend:        components.NewLegend(t),
		notifier:      components.NewNotifier(t),
		modal:         components.NewModal(t),
		helpScreen:    components.NewHelpScreen(t),
		dirty:         true,
		packagesTitle: titlePackagesDefault,
	}
	l.grid = &titledGrid{Grid: tview.NewGrid(), layout: l}
	return l
}

func (l *Layout) setupLayout() {
	// Search and counter
	searchRow := tview.NewFlex().SetDirection(tview.FlexColumn).
		AddItem(l.search.Field(), 0, 1, false).
		AddItem(l.search.Counter(), 0, 1, false)

	l.filtersArea = tview.NewFrame(searchRow).
		SetBorders(0, 0, 0, 0, widePadding, widePadding)

	l.tableFrame = tview.NewFrame(l.table.Primitive()).
		SetBorders(0, 0, 0, 0, 0, 0)

	// Left column with search and table
	l.leftColumn = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(l.filtersArea, 2, 0, false).
		AddItem(l.tableFrame, 0, 1, false)

	// Central content: table takes the rest, details has a fixed width set
	// by Resize.
	l.mainContent = tview.NewFlex().SetDirection(tview.FlexColumn).
		AddItem(l.leftColumn, 0, 1, false).
		AddItem(l.details.View(), components.DetailsMinWidth, 0, false)

	// Status line: messages on the left, short help on the right
	l.statusRow = tview.NewFlex().SetDirection(tview.FlexColumn).
		AddItem(l.notifier.View(), 0, 1, false).
		AddItem(l.legend.View(), l.legend.Width(), 0, false)

	l.logHeight = outputHeight
	l.grid.SetColumns(0).SetBorders(true)
	l.arrangeRows()
}

// arrangeRows lays out the grid: main content, the Log (when visible, full
// width) and the status line. A hidden Log is left out entirely: a row of
// size 0 would be a flexible row in tview, not an empty one.
func (l *Layout) arrangeRows() {
	l.grid.Clear()
	l.grid.AddItem(l.mainContent, 0, 0, 1, 1, 0, 0, true)
	if l.logHidden {
		l.grid.SetRows(0, 1)
		l.grid.AddItem(l.statusRow, 1, 0, 1, 1, 0, 0, false)
		return
	}
	l.grid.SetRows(0, l.logHeight, 1)
	l.grid.AddItem(l.output.View(), 1, 0, 1, 1, 0, 0, false)
	l.grid.AddItem(l.statusRow, 2, 0, 1, 1, 0, 0, false)
}

// maxLogHeight leaves room for the package table, the status line and
// borders.
func (l *Layout) maxLogHeight() int {
	if l.height == 0 {
		return outputHeight
	}
	return max(l.height-minMainHeight-1-4, minLogHeight)
}

func (l *Layout) ToggleLog() {
	l.logHidden = !l.logHidden
	l.arrangeRows()
}

func (l *Layout) ShowLog() {
	if l.logHidden {
		l.ToggleLog()
	}
}

func (l *Layout) ResizeLog(delta int) {
	if l.logHidden {
		return
	}
	l.logHeight = min(max(l.logHeight+delta, minLogHeight), l.maxLogHeight())
	l.arrangeRows()
}

func (l *Layout) ApplyPrefs(borders, details, log bool, logHeight int) {
	l.bordersHidden, l.detailsHidden, l.logHidden = !borders, !details, !log
	l.logHeight = max(logHeight, minLogHeight)
	if l.height > 0 {
		l.logHeight = min(l.logHeight, l.maxLogHeight())
	}
	l.dirty = true
	l.arrangeRows()
}

func (l *Layout) LogVisible() bool { return !l.logHidden }

func (l *Layout) Setup() {
	l.setupLayout()
}

func (l *Layout) Root() tview.Primitive {
	return l.grid
}

func (l *Layout) Width() int  { return l.width }
func (l *Layout) Height() int { return l.height }

func (l *Layout) ToggleBorders() {
	l.bordersHidden = !l.bordersHidden
	l.dirty = true
}

func (l *Layout) ToggleDetails() {
	l.detailsHidden = !l.detailsHidden
	l.dirty = true
}

func (l *Layout) Resize(width, height int) {
	if !l.dirty && width == l.width && height == l.height {
		return
	}
	l.width, l.height, l.dirty = width, height, false

	l.bordersShown = !l.bordersHidden && width > NoBordersWidth
	l.grid.SetBorders(l.bordersShown)
	l.details.SetInlineTitle(!l.bordersShown)
	l.output.SetInlineTitle(!l.bordersShown)

	pad := widePadding
	if width <= CompactPadWidth {
		pad = compactPadding
	}
	l.filtersArea.SetBorders(0, 0, 0, 0, pad, pad)
	// The table pads itself: its selection marker columns (" ▶" and "◀ ")
	// sit one column in from the border.
	l.tableFrame.SetBorders(0, 0, 0, 0, 0, 0)

	l.detailsShown = !l.detailsHidden && width > HideDetailsWidth
	detailsWidth := 0
	if l.detailsShown {
		detailsWidth = max(components.DetailsMinWidth, width/4)
	}
	l.mainContent.ResizeItem(l.details.View(), detailsWidth, 0)

	l.search.SetCompact(width <= CompactPadWidth)

	// Keep the Log within bounds after the screen shrank.
	if h := min(l.logHeight, l.maxLogHeight()); h != l.logHeight {
		l.logHeight = h
		l.arrangeRows()
	}
}

func (l *Layout) DetailsVisible() bool { return l.detailsShown }

func (l *Layout) SetPackagesTitle(title string) {
	if title == "" {
		title = titlePackagesDefault
	}
	l.packagesTitle = title
}

func (l *Layout) SetSelectedCount(n int) { l.selectedCount = n }

func (l *Layout) GetSearch() *components.Search   { return l.search }
func (l *Layout) GetTable() *components.Table     { return l.table }
func (l *Layout) GetDetails() *components.Details { return l.details }
func (l *Layout) GetOutput() *components.Output   { return l.output }
func (l *Layout) GetLegend() *components.Legend   { return l.legend }

// SetActivity shows background work in the status bar, before the help,
// and makes room for it.
func (l *Layout) SetActivity(text string) {
	l.legend.SetActivity(text)
	if l.statusRow != nil {
		l.statusRow.ResizeItem(l.legend.View(), l.legend.Width(), 0)
	}
}
func (l *Layout) GetNotifier() *components.Notifier     { return l.notifier }
func (l *Layout) GetModal() *components.Modal           { return l.modal }
func (l *Layout) GetHelpScreen() *components.HelpScreen { return l.helpScreen }

// drawTitles writes each panel's title onto the border above it and joins the
// details separator to the horizontal borders. The focused panel's title is
// highlighted.
func (l *Layout) drawTitles(screen tcell.Screen) {
	borderStyle := tcell.StyleDefault.Foreground(l.theme.BorderColor)
	if !l.bordersShown {
		// Join the details separator to the Log's top rule.
		if l.detailsShown && !l.logHidden {
			x, y, _, height := l.details.View().GetRect()
			screen.SetContent(x, y+height, tview.Borders.BottomT, nil, borderStyle)
		}
		return
	}

	titleStyle := tcell.StyleDefault.Foreground(l.theme.TitleColor)

	// indent is the number of border columns before the title.
	title := func(p tview.Primitive, text string, focused bool, indent int) {
		x, y, width, _ := p.GetRect()
		x, width = x+indent-1, width-indent+1
		style := titleStyle
		if focused {
			style = style.Reverse(true)
		}
		for i, ch := range []rune(" " + text + " ") {
			if i >= width-2 {
				break
			}
			screen.SetContent(x+1+i, y-1, ch, nil, style)
		}
	}

	packages := l.packagesTitle
	if l.selectedCount > 0 {
		packages += fmt.Sprintf(" (%d selected)", l.selectedCount)
	}
	title(l.leftColumn, packages, l.table.View().HasFocus(), 1)
	if !l.logHidden {
		title(l.output.View(), titleOutput, l.output.View().HasFocus(), 1)
	}
	if !l.detailsShown {
		return
	}
	title(l.details.View(), titleDetails, l.details.View().HasFocus(), 2)

	// The details panel draws its own vertical separator; give it proper
	// junctions with the borders above and below.
	x, y, _, height := l.details.View().GetRect()
	screen.SetContent(x, y-1, tview.Borders.TopT, nil, borderStyle)
	screen.SetContent(x, y+height, tview.Borders.BottomT, nil, borderStyle)
}
