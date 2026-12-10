package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bbrew/internal/config"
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

// fakeBrew puts a brew on PATH that records its arguments, one call a line.
func fakeBrew(t *testing.T) (calls func() []string) {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	script := "#!/bin/sh\necho \"$*\" >> " + log + "\n"
	if err := os.WriteFile(filepath.Join(dir, "brew"), []byte(script), 0o700); err != nil { // #nosec G306 -- must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() []string {
		b, _ := os.ReadFile(log)
		return strings.Fields(strings.ReplaceAll(strings.TrimSpace(string(b)), " ", "_"))
	}
}

// stubData serves a fixed package list, so a refresh after an action works.
type stubData struct {
	DataProviderInterface
	pkgs []models.Package
}

func (d *stubData) SetupData(Freshness) error                   { return nil }
func (d *stubData) FetchInstalledCaskNames() map[string]bool    { return d.installed() }
func (d *stubData) FetchInstalledFormulaNames() map[string]bool { return d.installed() }
func (d *stubData) installed() map[string]bool {
	m := map[string]bool{}
	for _, p := range d.pkgs {
		m[p.Name] = p.LocallyInstalled
	}
	return m
}
func (d *stubData) GetPackages() *[]models.Package {
	p := append([]models.Package{}, d.pkgs...)
	return &p
}

func selectAll(t *testing.T, s *AppService, screen tcell.SimulationScreen, pkgs []models.Package) {
	t.Helper()
	s.app.QueueUpdateDraw(func() {
		s.dataProvider = &stubData{pkgs: pkgs}
		*s.packages = pkgs
		*s.filteredPackages = pkgs
		s.setResults(s.filteredPackages, true)
	})
	waitFor(t, s.app, screen, pkgs[len(pkgs)-1].Name)
	screen.InjectKey(tcell.KeyRune, 'v', tcell.ModNone)
	waitFor(t, s.app, screen, "Select all shown")
	screen.InjectKey(tcell.KeyRune, 'a', tcell.ModNone)
	waitFor(t, s.app, screen, "selected)")
}

func waitCalls(t *testing.T, calls func() []string, want string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		var kept []string
		for _, c := range calls() {
			if !strings.HasPrefix(c, "--") { // brew --cellar etc. from the refresh
				kept = append(kept, c)
			}
		}
		got := strings.Join(kept, " ")
		if got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("brew calls:\n got %q\nwant %q", got, want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestSelectionRemoveRunsOneCallPerType(t *testing.T) {
	config.Set(config.Default())
	calls := fakeBrew(t)
	s, _, screen := newSimUI(t)
	selectAll(t, s, screen, []models.Package{
		{Name: "alpha", Type: models.PackageTypeFormula, LocallyInstalled: true},
		{Name: "beta", Type: models.PackageTypeFormula, LocallyInstalled: true},
		{Name: "gamma", Type: models.PackageTypeCask, LocallyInstalled: true},
	})
	screen.InjectKey(tcell.KeyRune, 'a', tcell.ModNone)
	waitFor(t, s.app, screen, "Actions: 3 selected")
	screen.InjectKey(tcell.KeyRune, 'r', tcell.ModNone)
	waitFor(t, s.app, screen, "Remove 3 packages?")
	waitFor(t, s.app, screen, "Uninstall") // the danger button, not Confirm
	if bg := cellBackground(s, screen, "Uninstall"); bg != s.theme.ErrorColor {
		t.Errorf("focused Uninstall background = %v, want the error colour %v", bg, s.theme.ErrorColor)
	}
	screen.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	waitCalls(t, calls, "uninstall_--formula_alpha_beta uninstall_--cask_gamma")
	waitCleared(t, s)
}

func TestSelectionPinOffersToUnselectCasks(t *testing.T) {
	config.Set(config.Default())
	calls := fakeBrew(t)
	s, _, screen := newSimUI(t)
	pkgs := []models.Package{
		{Name: "alpha", Type: models.PackageTypeFormula, LocallyInstalled: true},
		{Name: "gamma", Type: models.PackageTypeCask, LocallyInstalled: true},
	}
	selectAll(t, s, screen, pkgs)
	screen.InjectKey(tcell.KeyRune, 'a', tcell.ModNone)
	waitFor(t, s.app, screen, "Actions: 2 selected")
	screen.InjectKey(tcell.KeyRune, 'p', tcell.ModNone)
	waitFor(t, s.app, screen, "Unselect it and pin the other 1?")
	screen.InjectKey(tcell.KeyEnter, 0, tcell.ModNone) // unselect gamma
	waitFor(t, s.app, screen, "Pin 1 package?")
	screen.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	waitCalls(t, calls, "pin_alpha")
	waitCleared(t, s)
}

func TestSelectionNoneApplicableOnlyCancels(t *testing.T) {
	config.Set(config.Default())
	calls := fakeBrew(t)
	s, _, screen := newSimUI(t)
	pkgs := []models.Package{
		{Name: "gamma", Type: models.PackageTypeCask, LocallyInstalled: true},
		{Name: "delta", Type: models.PackageTypeCask, LocallyInstalled: true},
	}
	selectAll(t, s, screen, pkgs)
	screen.InjectKey(tcell.KeyRune, 'a', tcell.ModNone)
	waitFor(t, s.app, screen, "Actions: 2 selected")
	// Pin does not apply to casks: the menu shows it dimmed with the
	// reason, and choosing it only says so.
	waitFor(t, s.app, screen, "Pin (exclude from Update all) (all selected: cask)")
	screen.InjectKey(tcell.KeyRune, 'p', tcell.ModNone)
	waitFor(t, s.app, screen, "Pin (exclude from Update all): all selected: cask")
	screen.InjectKey(tcell.KeyEsc, 0, tcell.ModNone)
	waitFor(t, s.app, screen, "(2 selected)")
	for _, c := range calls() {
		if strings.HasPrefix(c, "pin") {
			t.Errorf("brew called: %q", c)
		}
	}
	if s.selection.len() != 2 {
		t.Errorf("selection changed: %d", s.selection.len())
	}
}

// waitCleared waits for a successful action to clear the selection.
func waitCleared(t *testing.T, s *AppService) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for s.selection.len() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("selection not cleared after the action")
		}
		time.Sleep(10 * time.Millisecond)
	}
	done := make(chan struct{}) // let the clearing update finish
	s.app.QueueUpdate(func() { close(done) })
	<-done
}

// cellBackground returns the background colour of the first cell of text
// on the screen.
func cellBackground(s *AppService, screen tcell.SimulationScreen, text string) tcell.Color {
	var bg tcell.Color
	done := make(chan struct{})
	s.app.QueueUpdateDraw(func() {})
	s.app.QueueUpdate(func() {
		defer close(done)
		cells, width, _ := screen.GetContents()
		txt := screenText(screen)
		b := strings.Index(txt, text)
		if b < 0 {
			return
		}
		// cells count runes, and screenText ends each line with a newline
		i := len([]rune(txt[:b])) - strings.Count(txt[:b], "\n")
		if i < len(cells) && width > 0 {
			_, bg, _ = cells[i].Style.Decompose()
		}
	})
	<-done
	return bg
}
