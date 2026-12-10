package components

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"bbrew/internal/ui/theme"
)

// MessageMinDuration is how long a status message stays visible before a
// queued message may replace it.
const MessageMinDuration = 3 * time.Second

// maxPendingMessages bounds the queue so a burst of progress messages does not
// lag far behind; the oldest pending messages are dropped first.
const maxPendingMessages = 5

type statusMessage struct {
	text  string
	color tcell.Color
}

// Notifier shows status messages one at a time. Each message stays for at
// least MessageMinDuration; messages arriving sooner are queued. The last
// message stays until another one replaces it.
//
// Messages that queue up behind one another form a run, and while it lasts
// each shows its place in it, e.g. "Installed wget [2/3]". The total grows
// at once as messages arrive. The counter is dropped MessageMinDuration
// after the last message of the run appears.
type Notifier struct {
	view  *tview.TextView
	theme *theme.Theme

	mu        sync.Mutex
	queue     []statusMessage
	current   statusMessage // the message on screen
	progress  string        // shown after an in-progress message; see SetProgress
	index     int           // its place in the run; 0 when no run
	total     int           // messages in the run
	shownAt   time.Time
	timer     *time.Timer
	scheduler func(func()) // runs a function on the UI goroutine and redraws
}

func NewNotifier(theme *theme.Theme) *Notifier {
	notifierView := tview.NewTextView().
		SetDynamicColors(true).
		SetTextAlign(tview.AlignLeft)

	return &Notifier{
		view:  notifierView,
		theme: theme,
	}
}

// SetScheduler sets how queued messages get displayed later from a timer,
// typically a wrapper around tview.Application.QueueUpdateDraw.
func (n *Notifier) SetScheduler(scheduler func(func())) {
	n.scheduler = scheduler
}

func (n *Notifier) View() *tview.TextView {
	return n.view
}

// ShowInfo shows a neutral message.
func (n *Notifier) ShowInfo(message string) {
	n.push(message, n.theme.DefaultTextColor)
}

func (n *Notifier) ShowSuccess(message string) {
	n.push(message, n.theme.SuccessColor)
}

func (n *Notifier) ShowWarning(message string) {
	n.push(message, n.theme.WarningColor)
}

func (n *Notifier) ShowError(message string) {
	n.push(message, n.theme.ErrorColor)
}

func (n *Notifier) Clear() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.queue = nil
	n.current, n.index, n.total = statusMessage{}, 0, 0
	n.view.Clear()
}

func (n *Notifier) push(text string, color tcell.Color) {
	n.mu.Lock()
	defer n.mu.Unlock()

	msg := statusMessage{text: text, color: color}
	if n.scheduler == nil || (len(n.queue) == 0 && time.Since(n.shownAt) >= MessageMinDuration) {
		n.index, n.total = 1, 1
		n.display(msg)
		return
	}

	if n.total == 0 { // the message on screen starts the run
		n.index, n.total = 1, 1
	}
	n.total++
	n.queue = append(n.queue, msg)
	if drop := len(n.queue) - maxPendingMessages; drop > 0 {
		n.queue = n.queue[drop:]
		n.total -= drop // count only messages that will be shown
	}
	n.render()
	n.armTimer()
}

// SetProgress shows p after the message on screen when it is an
// in-progress one (ending in "..."), e.g. "Fetching 0-ad... 405 MB"; ""
// removes it. A new message drops it.
func (n *Notifier) SetProgress(p string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if !strings.HasSuffix(n.current.text, "...") || n.progress == p {
		return
	}
	n.progress = p
	n.render()
}

// display shows a message now. Caller holds n.mu.
func (n *Notifier) display(msg statusMessage) {
	n.shownAt = time.Now()
	n.current = msg
	n.progress = ""
	n.render()
}

// render draws the current message with the run counter, if any. Caller
// holds n.mu.
func (n *Notifier) render() {
	text := n.current.text
	if n.progress != "" {
		text += " " + n.progress
	}
	if n.total > 1 {
		text += fmt.Sprintf(" [%d/%d]", n.index, n.total)
	}
	n.view.SetTextColor(n.current.color).SetText(" " + tview.Escape(text) + " ")
}

// armTimer schedules the next queued message. Caller holds n.mu.
func (n *Notifier) armTimer() {
	if n.timer != nil {
		return
	}
	wait := max(MessageMinDuration-time.Since(n.shownAt), 0)
	n.timer = time.AfterFunc(wait, func() {
		n.scheduler(n.next)
	})
}

// next shows the next queued message, or when none is left ends the run
// and drops the counter; runs on the UI goroutine.
func (n *Notifier) next() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.timer = nil
	if len(n.queue) == 0 {
		if n.total > 1 {
			n.index, n.total = 0, 0
			n.render()
		}
		return
	}
	n.index++
	n.display(n.queue[0])
	n.queue = n.queue[1:]
	// Come back for the next message, or to drop the counter.
	n.armTimer()
}
