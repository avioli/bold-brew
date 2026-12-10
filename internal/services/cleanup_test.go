package services

import (
	"testing"

	"github.com/gdamore/tcell/v2"

	"bbrew/internal/config"
	"bbrew/internal/models"
)

func showPackages(t *testing.T, s *AppService, screen tcell.SimulationScreen, pkgs []models.Package) {
	t.Helper()
	s.app.QueueUpdateDraw(func() {
		s.dataProvider = &stubData{pkgs: pkgs}
		*s.packages = pkgs
		*s.filteredPackages = pkgs
		s.setResults(s.filteredPackages, true)
	})
	waitFor(t, s.app, screen, pkgs[len(pkgs)-1].Name)
}

func TestCleanupOne(t *testing.T) {
	config.Set(config.Default())
	calls := fakeBrew(t)
	s, _, screen := newSimUI(t)
	showPackages(t, s, screen, []models.Package{{Name: "jq", Type: models.PackageTypeFormula}})
	screen.InjectKey(tcell.KeyRune, 'a', tcell.ModNone)
	waitFor(t, s.app, screen, "Clean up downloads")
	screen.InjectKey(tcell.KeyRune, 'c', tcell.ModNone)
	waitFor(t, s.app, screen, "Clean up 1 package?")
	screen.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	waitCalls(t, calls, "cleanup_--prune=all_jq")
}

func TestCleanupAllChoosesPrune(t *testing.T) {
	config.Set(config.Default())
	calls := fakeBrew(t)
	s, _, screen := newSimUI(t)
	showPackages(t, s, screen, []models.Package{{Name: "jq", Type: models.PackageTypeFormula}})
	screen.InjectKey(tcell.KeyRune, 'a', tcell.ModNone)
	waitFor(t, s.app, screen, "Clean up all")
	screen.InjectKey(tcell.KeyRune, 'C', tcell.ModNone)
	waitFor(t, s.app, screen, "Every download")
	screen.InjectKey(tcell.KeyTab, 0, tcell.ModNone) // brew cleanup -> Every download
	screen.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	waitCalls(t, calls, "cleanup_--prune=all")
}

func TestInstallDimmedWhenInstalled(t *testing.T) {
	config.Set(config.Default())
	calls := fakeBrew(t)
	s, _, screen := newSimUI(t)
	showPackages(t, s, screen, []models.Package{{Name: "jq", Type: models.PackageTypeFormula, LocallyInstalled: true}})
	screen.InjectKey(tcell.KeyRune, 'a', tcell.ModNone)
	waitFor(t, s.app, screen, "i Install (already installed)")
	screen.InjectKey(tcell.KeyRune, 'i', tcell.ModNone)
	waitFor(t, s.app, screen, "Install: already installed")
	waitCalls(t, calls, "")
}
