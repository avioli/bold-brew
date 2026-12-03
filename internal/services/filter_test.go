package services

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"bbrew/internal/models"
)

func TestPackageFilterTitle(t *testing.T) {
	tests := []struct {
		filter PackageFilter
		want   string
	}{
		{PackageFilter{}, "Formulas & Casks"},
		{PackageFilter{Kind: KindFormulae}, "Formulas"},
		{PackageFilter{Kind: KindCasks}, "Casks"},
		{PackageFilter{Status: StatusInstalled}, "Installed Formulas & Casks"},
		{PackageFilter{Status: StatusInstalled, Kind: KindCasks}, "Installed Casks"},
		{PackageFilter{Status: StatusOutdated, Kind: KindFormulae}, "Outdated Formulas"},
		{PackageFilter{Status: StatusLeaves}, "Leaves"},
		{PackageFilter{Status: StatusLeaves, Kind: KindCasks}, "Cask Leaves"},
		{PackageFilter{Status: StatusOutdated | StatusLeaves, Kind: KindFormulae}, "Outdated Formula Leaves"},
		{PackageFilter{Status: StatusInstalled | StatusOutdated}, "Outdated Formulas & Casks"},
		{PackageFilter{Status: StatusNew | StatusDeprecated, Kind: KindCasks}, "New Deprecated Casks"},
	}
	for _, tt := range tests {
		if got := tt.filter.Title(); got != tt.want {
			t.Errorf("%+v.Title() = %q, want %q", tt.filter, got, tt.want)
		}
	}
}

func TestPackageFilterLabel(t *testing.T) {
	f := PackageFilter{Status: StatusInstalled | StatusOutdated | StatusLeaves, Kind: KindCasks}
	if got, want := f.Label(), "Outdated+Leaves+Casks"; got != want {
		t.Errorf("Label() = %q, want %q", got, want)
	}
	if got := (PackageFilter{}).Label(); got != "" {
		t.Errorf("empty filter label = %q", got)
	}
}

func TestPackageFilterStacks(t *testing.T) {
	leaf := models.Package{LocallyInstalled: true, InstalledOnRequest: true}
	outdatedLeaf := leaf
	outdatedLeaf.Outdated = true
	outdatedDep := models.Package{LocallyInstalled: true, Outdated: true}
	newPkg := models.Package{New: true}
	disabled := models.Package{LocallyInstalled: true, Disabled: true}

	f := PackageFilter{Status: StatusOutdated | StatusLeaves}
	for pkg, want := range map[*models.Package]bool{&leaf: false, &outdatedLeaf: true, &outdatedDep: false, &newPkg: false} {
		if got := f.Matches(*pkg); got != want {
			t.Errorf("outdated+leaves Matches(%+v) = %v", *pkg, got)
		}
	}
	if !(PackageFilter{Status: StatusInstalled | StatusDeprecated}).Matches(disabled) {
		t.Error("installed+deprecated should match a disabled installed package")
	}
	if (PackageFilter{Status: StatusNew | StatusInstalled}).Matches(newPkg) {
		t.Error("new+installed should not match an uninstalled new package")
	}
}

func TestToggleStatusImpliedInstalled(t *testing.T) {
	var f PackageFilter
	f.ToggleStatus(StatusOutdated)
	if !f.InstalledImplied() {
		t.Fatal("outdated should imply installed")
	}
	f.ToggleStatus(StatusInstalled) // no effect while implied
	if f.Has(StatusInstalled) {
		t.Error("installed was set while implied")
	}
	f.ToggleStatus(StatusOutdated)
	if f.Status != StatusAll {
		t.Errorf("status = %v, want none", f.Status)
	}
}

func TestParseStatus(t *testing.T) {
	if got := parseStatus("outdated+leaves"); got != StatusOutdated|StatusLeaves {
		t.Errorf("got %v", got)
	}
	if got := parseStatus("none"); got != StatusAll {
		t.Errorf("none: got %v", got)
	}
}

func TestFilterPickerStacks(t *testing.T) {
	s, _, screen := newSimUI(t)
	key := func(r rune) { screen.InjectKey(tcell.KeyRune, r, tcell.ModNone) }

	key('f')
	waitFor(t, s.app, screen, "Filter (Esc to close)")
	key('o')
	key('l')
	// Wait for both keys: "(implied)" already shows after the first.
	text := waitFor(t, s.app, screen, "Outdated Leaves")
	if !strings.Contains(text, "Installed (implied)") {
		t.Errorf("installed not shown as implied:\n%s", text)
	}
	key('i') // no effect while implied
	key('d')
	waitFor(t, s.app, screen, "Outdated Deprecated Leaves")
	if want := StatusOutdated | StatusLeaves | StatusDeprecated; s.activeFilter.Status != want {
		t.Errorf("status = %v, want %v", s.activeFilter.Status, want)
	}
}
