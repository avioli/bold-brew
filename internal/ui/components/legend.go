package components

import (
	"github.com/rivo/tview"

	"bbrew/internal/ui/theme"
)

// LegendText is the short help line shown in the status bar.
const LegendText = "? Help | Esc/q Quit"

type Legend struct {
	view     *tview.TextView
	theme    *theme.Theme
	activity string // background work, shown before the help
}

func NewLegend(theme *theme.Theme) *Legend {
	legendView := tview.NewTextView().
		SetDynamicColors(true).
		SetTextAlign(tview.AlignRight).
		SetTextColor(theme.LegendColor).
		SetText(LegendText)

	return &Legend{
		view:  legendView,
		theme: theme,
	}
}

func (l *Legend) View() *tview.TextView {
	return l.view
}

// SetActivity shows background work, e.g. "disk 120/458 · reload", before
// the help; "" for none.
func (l *Legend) SetActivity(text string) {
	l.activity = text
	l.view.SetText(l.text())
}

func (l *Legend) text() string {
	if l.activity == "" {
		return LegendText
	}
	return "[::d]" + tview.Escape(l.activity) + "[::-] | " + LegendText
}

// Width is the number of columns the legend needs.
func (l *Legend) Width() int {
	return tview.TaggedStringWidth(l.text()) + 1
}
