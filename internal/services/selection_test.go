package services

import (
	"strings"
	"testing"

	"bbrew/internal/models"

	"github.com/gdamore/tcell/v2"
)

func TestSelectionSpaceAndEsc(t *testing.T) {
	s, _, screen := newSimUI(t)
	pkgs := []models.Package{
		{Name: "alpha", Type: models.PackageTypeFormula, Version: "1.0"},
		{Name: "beta", Type: models.PackageTypeFormula, Version: "2.0"},
		{Name: "gamma", Type: models.PackageTypeCask, Version: "3.0"},
	}
	s.app.QueueUpdateDraw(func() {
		*s.packages = pkgs
		*s.filteredPackages = pkgs
		s.setResults(s.filteredPackages, true)
	})
	waitFor(t, s.app, screen, "gamma")

	space := func() { screen.InjectKey(tcell.KeyRune, ' ', tcell.ModNone) }
	space() // alpha, cursor to beta
	space() // beta, cursor to gamma
	text := waitFor(t, s.app, screen, "2 packages selected")
	lines := map[string]string{}
	for _, l := range strings.Split(text, "\n") {
		for _, n := range []string{"alpha", "beta", "gamma"} {
			if strings.Contains(l, n) {
				lines[n] = l
			}
		}
	}
	for n, want := range map[string]bool{"alpha": true, "beta": true, "gamma": false} {
		got := strings.Contains(lines[n], "▶") && strings.Contains(lines[n], "◀")
		if got != want {
			t.Errorf("%s selected = %v, want %v: %q", n, got, want, lines[n])
		}
	}
	if !s.selection.has(&pkgs[0]) || s.selection.has(&pkgs[2]) {
		t.Error("selection state does not match")
	}

	screen.InjectKey(tcell.KeyEsc, 0, tcell.ModNone)
	text = waitFor(t, s.app, screen, "Selection cleared")
	if strings.Contains(text, "▶") || s.selection.len() != 0 {
		t.Errorf("Esc did not clear the selection:\n%s", text)
	}
}

// TestCursorHighlightIsEven checks that the cursor row's reverse video
// leaves the same gap to the panel border on both sides.
func TestCursorHighlightIsEven(t *testing.T) {
	s, _, screen := newSimUI(t)
	pkgs := []models.Package{{Name: "alpha", Type: models.PackageTypeFormula, Version: "1.0"}}
	s.app.QueueUpdateDraw(func() {
		*s.packages = pkgs
		*s.filteredPackages = pkgs
		s.setResults(s.filteredPackages, true)
	})
	waitFor(t, s.app, screen, "alpha")

	var first, last, left, right int
	s.app.QueueUpdateDraw(func() {}) // settle
	readScreen(s.app, screen)
	cells, w, h := screen.GetContents()
	for y := 0; y < h; y++ {
		row := cells[y*w : (y+1)*w]
		first, last = -1, -1
		if string(row[0].Runes) != "│" {
			continue // the focused panel title is reversed too
		}
		for x, c := range row {
			if _, _, attr := c.Style.Decompose(); attr&tcell.AttrReverse != 0 {
				if first < 0 {
					first = x
				}
				last = x
			}
		}
		if first < 0 {
			continue
		}
		left, right = first-1, last+1
		for left >= 0 && string(row[left].Runes) != "│" {
			left--
		}
		for right < w && string(row[right].Runes) != "│" {
			right++
		}
		break
	}
	if first < 0 {
		t.Fatal("no highlighted row")
	}
	if gl, gr := first-left-1, right-last-1; gl != gr {
		t.Errorf("highlight gap to border: left %d, right %d", gl, gr)
	}
}

func TestSelectMenu(t *testing.T) {
	s, _, screen := newSimUI(t)
	pkgs := []models.Package{
		{Name: "alpha", Type: models.PackageTypeFormula, LocallyInstalled: true, Outdated: true},
		{Name: "beta", Type: models.PackageTypeFormula, LocallyInstalled: true, InstalledOnRequest: true},
		{Name: "gamma", Type: models.PackageTypeCask},
	}
	s.app.QueueUpdateDraw(func() {
		*s.packages = pkgs
		*s.filteredPackages = pkgs
		s.setResults(s.filteredPackages, true)
	})
	waitFor(t, s.app, screen, "gamma")
	key := func(r rune) { screen.InjectKey(tcell.KeyRune, r, tcell.ModNone) }
	selected := func() (names []string) {
		done := make(chan struct{})
		s.app.QueueUpdate(func() {
			for i := range pkgs {
				if s.selection.has(&pkgs[i]) {
					names = append(names, pkgs[i].Name)
				}
			}
			close(done)
		})
		<-done
		return names
	}

	key('v')
	waitFor(t, s.app, screen, "Select all shown")
	key('o')
	waitFor(t, s.app, screen, "1 package selected")
	if got := strings.Join(selected(), ","); got != "alpha" {
		t.Errorf("vo: %s", got)
	}
	key('v')
	waitFor(t, s.app, screen, "Select all shown")
	key('i')
	waitFor(t, s.app, screen, "2 packages selected")
	if got := strings.Join(selected(), ","); got != "beta,gamma" {
		t.Errorf("vi: %s", got)
	}
	key('v')
	waitFor(t, s.app, screen, "Select all shown")
	key('a')
	waitFor(t, s.app, screen, "Formulas & Casks (3 selected)")
}
