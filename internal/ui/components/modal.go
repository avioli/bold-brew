package components

import (
	"bbrew/internal/ui/theme"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type Modal struct {
	view      *tview.Modal
	theme     *theme.Theme
	activated tcell.Style // the focused button's usual style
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
		view:      modal,
		theme:     theme,
		activated: activatedStyle,
	}
}

func (m *Modal) View() *tview.Modal {
	return m.view
}

func (m *Modal) Build(text string, confirmFunc func(), cancelFunc func()) *tview.Modal {
	m.view.SetButtonActivatedStyle(m.activated) // after a BuildDanger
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

// dangerModal draws its modal with the focused button in the error colour
// while the first (confirm) button has focus. tview's Form gives every
// button the form's style on each draw, so that is the only way to colour
// one button: switch the style before drawing.
type dangerModal struct {
	*tview.Modal
	m *Modal
}

func (d dangerModal) Draw(screen tcell.Screen) {
	style := d.m.activated
	var form *tview.Form
	d.Focus(func(p tview.Primitive) { form, _ = p.(*tview.Form) })
	if form != nil {
		if _, button := form.GetFocusedItemIndex(); button <= 0 {
			style = tcell.StyleDefault.Background(d.m.theme.ErrorColor).Foreground(tcell.ColorBlack).Bold(true)
		}
	}
	d.SetButtonActivatedStyle(style)
	d.Modal.Draw(screen)
}

// BuildDanger is Build for an action that is hard to undo: the confirm
// button is labelled label (e.g. "Uninstall") and shown in the error colour
// while it has focus.
func (m *Modal) BuildDanger(text, label string, confirmFunc func(), cancelFunc func()) tview.Primitive {
	m.Build(text, confirmFunc, cancelFunc)
	m.view.ClearButtons().AddButtons([]string{"  " + label + "  ", "  Cancel  "})
	return dangerModal{Modal: m.view, m: m}
}

// BuildChoice is a modal with one button per label; done gets the index
// of the button pressed, or -1 for Esc. The last label should be the one
// that does nothing, like Cancel.
func (m *Modal) BuildChoice(text string, labels []string, done func(index int)) *tview.Modal {
	m.view.SetButtonActivatedStyle(m.activated)
	m.view.ClearButtons()
	padded := make([]string, len(labels))
	for i, l := range labels {
		padded[i] = "  " + l + "  "
	}
	m.view.SetText(text).AddButtons(padded).SetDoneFunc(func(i int, _ string) { done(i) })
	return m.view
}

// BuildNotice is a modal with only a Cancel button, for when there is
// nothing to confirm. Cancel and Esc both call closeFunc.
func (m *Modal) BuildNotice(text string, closeFunc func()) *tview.Modal {
	m.view.SetButtonActivatedStyle(m.activated)
	m.view.ClearButtons()
	m.view.
		SetText(text).
		AddButtons([]string{"  Cancel  "}).
		SetDoneFunc(func(int, string) { closeFunc() })
	return m.view
}
