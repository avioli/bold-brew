package services

import (
	"sort"
	"strings"
	"sync"
)

// activity tracks background work for the status bar: each running task
// has a short label ("disk 120/458", "reload", "lookups 3"), shown on the
// right until it ends.
type activity struct {
	mu    sync.Mutex
	tasks map[string]string // by name: the label, e.g. name plus progress
	order map[string]int    // fixed display order
	show  func()            // draws text() soon, from any goroutine; set by the app
	shown string
}

// activityOrder is the display order of the known tasks.
var activityOrder = []string{"update", "reload", "taps", "disk", "disk-some", "lookups", "bbrew"}

func newActivity() *activity {
	order := map[string]int{}
	for i, n := range activityOrder {
		order[n] = i
	}
	return &activity{tasks: map[string]string{}, order: order}
}

// set shows task name with label ("" for just the name).
func (a *activity) set(name, label string) {
	if a == nil {
		return
	}
	if label == "" {
		label = name
	}
	a.mu.Lock()
	a.tasks[name] = label
	a.mu.Unlock()
	a.redraw()
}

// done removes task name.
func (a *activity) done(name string) {
	if a == nil {
		return
	}
	a.mu.Lock()
	delete(a.tasks, name)
	a.mu.Unlock()
	a.redraw()
}

// text is what the status bar shows, e.g. "disk 120/458 · reload".
func (a *activity) text() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	names := make([]string, 0, len(a.tasks))
	for n := range a.tasks {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return a.order[names[i]] < a.order[names[j]] })
	labels := make([]string, len(names))
	for i, n := range names {
		labels[i] = a.tasks[n]
	}
	return strings.Join(labels, " · ")
}

// redraw passes the text on when it changed.
func (a *activity) redraw() {
	if a.show == nil {
		return
	}
	text := a.text()
	a.mu.Lock()
	if text == a.shown {
		a.mu.Unlock()
		return
	}
	a.shown = text
	a.mu.Unlock()
	a.show()
}
