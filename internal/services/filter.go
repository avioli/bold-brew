package services

import (
	"runtime"
	"strings"

	"bbrew/internal/models"
)

// StatusFilter is a set of status filters. They stack: a package must pass
// every one that is set.
type StatusFilter uint8

const (
	StatusInstalled  StatusFilter = 1 << iota
	StatusOutdated                // installed, with an update available
	StatusLeaves                  // installed on request, not as a dependency
	StatusNew                     // first seen by bbrew recently (see newpackages.go)
	StatusDeprecated              // deprecated or disabled by Homebrew
	StatusOtherOS                 // only installs on another operating system

	StatusAll StatusFilter = 0 // no status filter
)

// statusOrder lists the status filters in display order, with the names
// used by the view.filter setting and the words used in labels and titles.
var statusOrder = []struct {
	bit         StatusFilter
	name, label string
}{
	{StatusInstalled, "installed", "Installed"},
	{StatusOutdated, "outdated", "Outdated"},
	{StatusLeaves, "leaves", "Leaves"},
	{StatusNew, "new", "New"},
	{StatusDeprecated, "deprecated", "Deprecated"},
	{StatusOtherOS, "other-os", "Other OS"},
}

// impliesInstalled are the filters that only ever match installed packages.
const impliesInstalled = StatusOutdated | StatusLeaves

// KindFilter narrows packages by their kind.
type KindFilter int

const (
	KindAll KindFilter = iota
	KindFormulae
	KindCasks
)

// PackageFilter combines status filters and a kind filter, e.g.
// Outdated+Leaves+Casks.
type PackageFilter struct {
	Status StatusFilter
	Kind   KindFilter
}

// IsNone reports whether no filter is active.
func (f PackageFilter) IsNone() bool {
	return f.Status == StatusAll && f.Kind == KindAll
}

// Has reports whether the status filter s is set.
func (f PackageFilter) Has(s StatusFilter) bool { return f.Status&s != 0 }

// InstalledImplied reports whether Installed is in effect because of another
// filter (Outdated or Leaves) rather than set on its own.
func (f PackageFilter) InstalledImplied() bool {
	return !f.Has(StatusInstalled) && f.Has(impliesInstalled)
}

// effective is the status set without Installed when another filter implies
// it, so labels do not say "Installed+Outdated".
func (f PackageFilter) effective() StatusFilter {
	if f.Has(impliesInstalled) {
		return f.Status &^ StatusInstalled
	}
	return f.Status
}

// Matches reports whether a package passes the filter.
func (f PackageFilter) Matches(pkg models.Package) bool {
	if f.Has(StatusInstalled|impliesInstalled) && !pkg.LocallyInstalled {
		return false
	}
	if f.Has(StatusOutdated) && !pkg.Outdated {
		return false
	}
	if f.Has(StatusLeaves) && !pkg.InstalledOnRequest {
		return false
	}
	if f.Has(StatusNew) && !pkg.New {
		return false
	}
	if f.Has(StatusDeprecated) && !pkg.Deprecated && !pkg.Disabled {
		return false
	}
	if f.Has(StatusOtherOS) && pkg.AvailableOn(runtime.GOOS) {
		return false
	}

	switch f.Kind {
	case KindFormulae:
		return pkg.Type == models.PackageTypeFormula
	case KindCasks:
		return pkg.Type == models.PackageTypeCask
	}
	return true
}

// statusWords returns the label words of the effective status filters.
func (f PackageFilter) statusWords() []string {
	eff := f.effective()
	var words []string
	for _, s := range statusOrder {
		if eff&s.bit != 0 {
			words = append(words, s.label)
		}
	}
	return words
}

// Label describes the filter, e.g. "Outdated+Leaves+Casks", or "" when none.
func (f PackageFilter) Label() string {
	words := f.statusWords()
	if kind := map[KindFilter]string{KindFormulae: "Formulae", KindCasks: "Casks"}[f.Kind]; kind != "" {
		words = append(words, kind)
	}
	return strings.Join(words, "+")
}

// Title is the package panel heading for the filter, e.g. "Formulas",
// "Installed Casks", "Outdated Formula Leaves" or "New Deprecated Casks".
// Leaves read as a noun: "Cask Leaves", "Leaves".
func (f PackageFilter) Title() string {
	var words []string
	for _, w := range f.statusWords() {
		if w != "Leaves" {
			words = append(words, w)
		}
	}
	if f.Has(StatusLeaves) {
		if kind := map[KindFilter]string{KindFormulae: "Formula", KindCasks: "Cask"}[f.Kind]; kind != "" {
			words = append(words, kind)
		}
		words = append(words, "Leaves")
	} else {
		words = append(words, map[KindFilter]string{
			KindAll: "Formulas & Casks", KindFormulae: "Formulas", KindCasks: "Casks",
		}[f.Kind])
	}
	return strings.Join(words, " ")
}

// ToggleStatus switches one status filter on or off. Installed cannot be
// switched while another filter implies it.
func (f *PackageFilter) ToggleStatus(s StatusFilter) {
	if s == StatusInstalled && f.InstalledImplied() {
		return
	}
	f.Status ^= s
}

// ToggleKind sets the kind filter, or clears it if it is already set.
func (f *PackageFilter) ToggleKind(kind KindFilter) {
	if f.Kind == kind {
		f.Kind = KindAll
	} else {
		f.Kind = kind
	}
}

// parseStatus reads a view.filter setting such as "outdated+leaves"
// ("none" or unknown words give no filter for that word).
func parseStatus(setting string) StatusFilter {
	var st StatusFilter
	for _, word := range strings.Split(setting, "+") {
		for _, s := range statusOrder {
			if strings.TrimSpace(word) == s.name {
				st |= s.bit
			}
		}
	}
	return st
}

// configValues returns the view.filter and view.kind settings for the filter,
// the reverse of filterFromConfig.
func (f PackageFilter) configValues() (status, kind string) {
	var words []string
	for _, s := range statusOrder {
		if f.Status&s.bit != 0 {
			words = append(words, s.name)
		}
	}
	status = "none"
	if len(words) > 0 {
		status = strings.Join(words, "+")
	}
	kind = map[KindFilter]string{KindAll: "all", KindFormulae: "formulae", KindCasks: "casks"}[f.Kind]
	return status, kind
}
