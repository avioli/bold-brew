package components

import (
	"bbrew/internal/ui/theme"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type Modal struct {
	view  *tview.Modal
	theme *theme.Theme
}

func NewModal(theme *theme.Theme) *Modal {
	// Use green background with black text for activated button
	// Black text ensures consistent visibility across all terminal themes
	activatedStyle := tcell.StyleDefault.
		Background(theme.SuccessColor).
		Foreground(tcell.ColorBlack).
		Bold(true)

	modal := tview.NewModal().
		SetBackgroundColor(theme.ModalBgColor).
		SetTextColor(theme.DefaultTextColor).
		SetButtonBackgroundColor(theme.ButtonBgColor).
		SetButtonTextColor(theme.ButtonTextColor).
		SetButtonActivatedStyle(activatedStyle)

	return &Modal{
		view:  modal,
		theme: theme,
	}
}

func (m *Modal) View() *tview.Modal {
	return m.view
}

func (m *Modal) Build(text string, confirmFunc func(), cancelFunc func()) *tview.Modal {
	m.view.ClearButtons()
	m.view.
		SetText(text).
		// Add padding to button labels with spaces for better visual appearance
		AddButtons([]string{"  Confirm  ", "  Cancel  "}).
		SetDoneFunc(func(buttonIndex int, _ string) {
			switch buttonIndex {
			case 0:
				confirmFunc()
			case 1:
				cancelFunc()
			}
		})

	return m.view
}

// BuildDanger is Build for an action that is hard to undo: the confirm
// button is labelled label (e.g. "Uninstall") and shown in the error colour.
func (m *Modal) BuildDanger(text, label string, confirmFunc func(), cancelFunc func()) *tview.Modal {
	m.Build(text, confirmFunc, cancelFunc)
	m.view.ClearButtons().AddButtons([]string{"  " + label + "  ", "  Cancel  "})
	// The modal hands its form to Focus; that is the only way to a button.
	var form *tview.Form
	m.view.Focus(func(p tview.Primitive) { form, _ = p.(*tview.Form) })
	if form != nil && form.GetButtonCount() > 0 {
		form.GetButton(0).
			SetStyle(tcell.StyleDefault.Background(m.theme.ButtonBgColor).Foreground(m.theme.ErrorColor).Bold(true)).
			SetActivatedStyle(tcell.StyleDefault.Background(m.theme.ErrorColor).Foreground(tcell.ColorBlack).Bold(true))
	}
	return m.view
}

// BuildNotice is a modal with only a Cancel button, for when there is
// nothing to confirm. Cancel and Esc both call closeFunc.
func (m *Modal) BuildNotice(text string, closeFunc func()) *tview.Modal {
	m.view.ClearButtons()
	m.view.
		SetText(text).
		AddButtons([]string{"  Cancel  "}).
		SetDoneFunc(func(int, string) { closeFunc() })
	return m.view
}
