package components

import (
	"strings"
	"testing"

	"bbrew/internal/ui/theme"
)

func shown(n *Notifier) string { return strings.TrimSpace(n.view.GetText(true)) }

func TestNotifierRunCounter(t *testing.T) {
	n := NewNotifier(&theme.Theme{})
	n.SetScheduler(func(func()) {}) // timers do nothing; the test calls next
	defer func() {
		if n.timer != nil {
			n.timer.Stop()
		}
	}()

	n.ShowInfo("one")
	if got := shown(n); got != "one" {
		t.Fatalf("a lone message has no counter: %q", got)
	}
	n.ShowInfo("two")
	if got := shown(n); got != "one [1/2]" {
		t.Fatalf("the total grows at once: %q", got)
	}
	n.ShowInfo("three")
	if got := shown(n); got != "one [1/3]" {
		t.Fatalf("got %q", got)
	}
	n.next()
	if got := shown(n); got != "two [2/3]" {
		t.Fatalf("got %q", got)
	}
	n.next()
	if got := shown(n); got != "three [3/3]" {
		t.Fatalf("got %q", got)
	}
	n.next() // the last one has had its time: the counter goes
	if got := shown(n); got != "three" {
		t.Fatalf("counter should be dropped: %q", got)
	}
}

func TestNotifierRunCountsDroppedMessages(t *testing.T) {
	n := NewNotifier(&theme.Theme{})
	n.SetScheduler(func(func()) {})
	defer func() {
		if n.timer != nil {
			n.timer.Stop()
		}
	}()
	n.ShowInfo("m0")
	for i := 1; i <= maxPendingMessages+2; i++ {
		n.ShowInfo("m" + string(rune('0'+i)))
	}
	// m1 and m2 were dropped from the queue: 6 will be shown.
	if got := shown(n); got != "m0 [1/6]" {
		t.Fatalf("got %q", got)
	}
	n.next()
	if got := shown(n); got != "m3 [2/6]" {
		t.Fatalf("got %q", got)
	}
}

func TestNotifierProgress(t *testing.T) {
	n := NewNotifier(&theme.Theme{})
	n.ShowWarning("Fetching 0-ad...")
	n.SetProgress("405M")
	if got := shown(n); got != "Fetching 0-ad... 405M" {
		t.Fatalf("got %q", got)
	}
	n.ShowSuccess("Fetched 0-ad") // a new message drops it
	n.SetProgress("1 GB")         // and a finished one does not take it
	if got := shown(n); got != "Fetched 0-ad" {
		t.Fatalf("got %q", got)
	}
}

func TestLegendActivity(t *testing.T) {
	l := NewLegend(&theme.Theme{})
	plain := l.Width()
	l.SetActivity("disk 3/9")
	if l.Width() != plain+len("disk 3/9 | ") {
		t.Errorf("width %d, want %d", l.Width(), plain+len("disk 3/9 | "))
	}
	if got := l.View().GetText(true); got != "disk 3/9 | "+LegendText {
		t.Errorf("text %q", got)
	}
	l.SetActivity("")
	if l.Width() != plain {
		t.Error("width not restored")
	}
}
