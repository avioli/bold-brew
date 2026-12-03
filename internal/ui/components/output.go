package components

import (
	"bbrew/internal/ui/theme"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type Output struct {
	view        *tview.TextView
	theme       *theme.Theme
	inlineTitle bool
}

func NewOutput(theme *theme.Theme) *Output {
	output := &Output{
		view:  tview.NewTextView(),
		theme: theme,
	}

	output.view.SetDynamicColors(true)
	output.view.SetScrollable(true)
	output.view.SetWrap(true)
	output.view.SetTextAlign(tview.AlignLeft)
	output.view.SetBorder(false)
	output.view.SetBorderPadding(0, 0, 1, 1)
	output.view.SetDrawFunc(func(screen tcell.Screen, x, y, width, height int) (int, int, int, int) {
		// The padding set above applies to the inner rect returned here.
		innerX, innerWidth := x+1, width-2
		if !output.inlineTitle || height < 2 {
			return innerX, y, innerWidth, height
		}
		// Without the outer borders, keep a top rule with the title on it,
		// separating the Log from the panels above.
		borderStyle := tcell.StyleDefault.Foreground(theme.BorderColor)
		titleStyle := tcell.StyleDefault.Foreground(theme.TitleColor)
		if output.view.HasFocus() {
			titleStyle = titleStyle.Reverse(true)
		}
		for col := x; col < x+width; col++ {
			screen.SetContent(col, y, tview.Borders.Horizontal, nil, borderStyle)
		}
		for i, ch := range []rune(" Log ") {
			if 1+i >= width {
				break
			}
			screen.SetContent(x+1+i, y, ch, nil, titleStyle)
		}
		return innerX, y + 1, innerWidth, height - 1
	})
	return output
}

// SetInlineTitle draws a top rule with the "Log" title inside the panel. Turn
// it off when the layout draws the title on the outer border instead.
func (o *Output) SetInlineTitle(inline bool) {
	o.inlineTitle = inline
}

func (o *Output) View() *tview.TextView {
	return o.view
}

func (o *Output) Clear() {
	o.view.Clear()
}

func (o *Output) Write(text string) {
	o.view.SetText(text)
}

func (o *Output) Append(text string) {
	currentText := o.view.GetText(true)
	o.view.SetText(currentText + text)
}

func (o *Output) ScrollToEnd() {
	o.view.ScrollToEnd()
}
