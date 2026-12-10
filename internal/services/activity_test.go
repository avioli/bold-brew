package services

import "testing"

func TestActivity(t *testing.T) {
	a := newActivity()
	draws := 0
	a.show = func() { draws++ }
	a.set("lookups", "lookups 3")
	a.set("disk", "disk 1/9")
	a.set("reload", "")
	if got := a.text(); got != "reload · disk 1/9 · lookups 3" {
		t.Fatalf("text = %q", got)
	}
	a.set("disk", "disk 1/9") // unchanged: no redraw
	if draws != 3 {
		t.Errorf("draws = %d, want 3", draws)
	}
	a.done("reload")
	a.done("disk")
	a.done("lookups")
	if a.text() != "" {
		t.Errorf("left: %q", a.text())
	}
	var none *activity
	none.set("disk", "") // tests build the app without one
	none.done("disk")
}
