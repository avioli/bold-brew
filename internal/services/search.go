package services

import (
	"bbrew/internal/config"
	"bbrew/internal/models"
	"fmt"
	"runtime"
	"sort"
	"strings"

	"bbrew/internal/ui/components"

	"github.com/gdamore/tcell/v2"
)

// search filters the packages based on the search text and the current filter state.
func (s *AppService) search(searchText string, scrollToTop bool) {
	var filteredList []models.Package
	uniquePackages := make(map[string]bool)

	// Determine the source list based on the current filter state
	// If Brewfile mode is active, use brewfilePackages as the base source
	sourceList := s.packages
	if s.IsBrewfileMode() {
		sourceList = s.brewfilePackages
	} else {
		sourceList = s.availablePackages(sourceList)
	}
	s.availableTotal = len(*sourceList)

	// Apply active filter on the source list
	sourceList = s.applyFilter(sourceList)

	if searchText == "" {
		filteredList = *sourceList
	} else {
		searchTextLower := strings.ToLower(searchText)
		for _, info := range *sourceList {
			if strings.Contains(strings.ToLower(info.Name), searchTextLower) ||
				strings.Contains(strings.ToLower(info.DisplayName), searchTextLower) ||
				strings.Contains(strings.ToLower(info.Description), searchTextLower) {
				if !uniquePackages[info.Name] {
					filteredList = append(filteredList, info)
					uniquePackages[info.Name] = true
				}
			}
		}
	}

	s.applySortOrder(filteredList)
	*s.filteredPackages = filteredList
	s.setResults(s.filteredPackages, scrollToTop)
}

// availablePackages leaves out the packages that only install on another
// operating system, when view.hide_other_os is on. Installed ones stay.
func (s *AppService) availablePackages(list *[]models.Package) *[]models.Package {
	if !config.Get().View.HideOtherOS {
		return list
	}
	kept := make([]models.Package, 0, len(*list))
	for _, p := range *list {
		if p.LocallyInstalled || p.AvailableOn(runtime.GOOS) {
			kept = append(kept, p)
		}
	}
	return &kept
}

// applySortOrder sorts the list in place based on the active sort mode.
// SortBrewfile keeps the natural (Brewfile) order.
func (s *AppService) applySortOrder(list []models.Package) {
	switch s.activeSort {
	case models.SortByDownloads:
		sort.Slice(list, func(i, j int) bool {
			return list[i].Analytics90dDownloads > list[j].Analytics90dDownloads
		})
	case models.SortByName:
		sort.SliceStable(list, func(i, j int) bool {
			return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
		})
	case models.SortBySize:
		sort.SliceStable(list, func(i, j int) bool {
			return s.installedSize(list[i]) > s.installedSize(list[j])
		})
	case models.SortByRank:
		// Unranked packages (0) go last.
		sort.SliceStable(list, func(i, j int) bool {
			a, b := list[i].Analytics90dRank, list[j].Analytics90dRank
			if (a > 0) != (b > 0) {
				return a > 0
			}
			return a < b
		})
	default: // SortBrewfile - keep Brewfile order
	}
}

// CycleSortMode advances to the next sort mode and re-applies the search.
func (s *AppService) CycleSortMode() models.SortMode {
	s.activeSort = s.activeSort.Next(s.IsBrewfileMode())
	s.search(s.layout.GetSearch().Field().GetText(), false)
	return s.activeSort
}

// applyFilter filters packages based on the active filter.
func (s *AppService) applyFilter(sourceList *[]models.Package) *[]models.Package {
	if s.relation != nil {
		filteredSource := &[]models.Package{}
		for _, info := range *sourceList {
			if s.relation.members[info.Name] {
				*filteredSource = append(*filteredSource, info)
			}
		}
		return filteredSource
	}

	if s.activeFilter.IsNone() {
		return sourceList
	}

	filteredSource := &[]models.Package{}
	for _, info := range *sourceList {
		if s.activeFilter.Matches(info) {
			*filteredSource = append(*filteredSource, info)
		}
	}
	return filteredSource
}

// fullScanAfter is how many changed packages make a reload measure
// everything rather than just them.
const fullScanAfter = 50

// forceRefreshResults reads installed state again (package lists come from
// the cache) and updates the results in the UI.
func (s *AppService) forceRefreshResults() {
	_ = s.refreshResults(FreshInstalled)
}

// refreshResults reloads the package data as f says and updates the results
// in the UI. On error the data loaded before stays.
func (s *AppService) refreshResults(f Freshness) error {
	label := "reload"
	if f == FreshAll {
		label = "package lists"
	}
	s.activity.set("reload", label)
	defer s.activity.done("reload")
	err := s.dataProvider.SetupData(f)
	newPackages := s.dataProvider.GetPackages()

	// If in Brewfile mode, load tap packages and verify installed status
	s.mu.Lock()
	before := installedFingerprints(*s.packages)
	s.packages = newPackages

	if s.IsBrewfileMode() {
		s.fetchTapPackages()
		_ = s.loadBrewfilePackages()
		*s.filteredPackages = *s.brewfilePackages
	} else {
		installedCasks := s.dataProvider.FetchInstalledCaskNames()
		installedFormulae := s.dataProvider.FetchInstalledFormulaNames()
		for i := range *s.packages {
			pkg := &(*s.packages)[i]
			if pkg.Type == models.PackageTypeCask {
				pkg.LocallyInstalled = installedCasks[pkg.Name]
			} else {
				pkg.LocallyInstalled = installedFormulae[pkg.Name]
			}
		}
		*s.filteredPackages = *s.packages
	}
	changed := changedPackages(before, *s.packages)
	s.mu.Unlock()
	s.resetDependencyIndex()
	if s.rescanAll.Swap(false) || len(changed) > fullScanAfter {
		s.startDiskScan() // af, or much changed (a first start): everything
	} else {
		s.startScanSome(changed) // only what an action or Homebrew changed
	}
	s.requestReleaseDates()

	s.app.QueueUpdateDraw(func() {
		s.search(s.layout.GetSearch().Field().GetText(), false)
	})
	return err
}

// setResults updates the results table with the provided data and optionally scrolls to the top.
func (s *AppService) setResults(data *[]models.Package, scrollToTop bool) {
	sortColumn := -1
	switch s.activeSort {
	case models.SortByName:
		sortColumn = components.ColName
	case models.SortByDownloads:
		sortColumn = components.ColDownloads
	case models.SortByRank:
		sortColumn = components.ColRank
	case models.SortBySize:
		sortColumn = components.ColSize
	}

	rows := make([]components.Row, 0, len(*data))
	for _, info := range *data {
		row := components.Row{
			Type:         typeLetter(info.Type),
			Name:         info.Label(),
			Version:      info.Version,
			Description:  info.Description,
			Downloads:    fmt.Sprintf("%d", info.Analytics90dDownloads),
			Rank:         rankText(info.Analytics90dRank),
			Size:         s.sizeText(info),
			NameColor:    tcell.ColorDefault,
			VersionColor: tcell.ColorDefault,
			Selected:     s.selection.has(&info),
		}

		// Name color based on status, description with warning prefix
		switch {
		case info.Disabled:
			row.NameColor = tcell.ColorRed
			row.Description = "[DISABLED] " + row.Description
		case info.Deprecated:
			row.NameColor = tcell.ColorYellow
			row.Description = "[DEPRECATED] " + row.Description
		case info.LocallyInstalled:
			row.NameColor = tcell.ColorGreen
		}
		if info.New {
			// Under the New filter, packages already looked at say so.
			if info.Seen && s.activeFilter.Has(StatusNew) {
				row.Description = "[SEEN] " + row.Description
				if !s.noColor {
					row.GreyPrefix = len("[SEEN] ")
				}
			} else {
				row.Description = "[NEW] " + row.Description
			}
		}
		if info.LocallyInstalled && info.Outdated {
			row.VersionColor = tcell.ColorOrange
		}
		// Versions published very recently: yellow, or red when very fresh.
		_, release := s.releaseInfo(info)
		switch release {
		case components.ReleaseFresh:
			row.VersionColor = tcell.ColorRed
		case components.ReleaseRecent:
			row.VersionColor = tcell.ColorYellow
		}

		// Without colour: installed names bold, outdated versions underlined.
		// Disabled/deprecated already say so in the description.
		if s.noColor {
			if info.LocallyInstalled {
				row.NameAttr = tcell.AttrBold
			}
			if info.LocallyInstalled && info.Outdated {
				row.VersionAttr = tcell.AttrUnderline
			}
			if release != components.ReleaseOld {
				row.VersionAttr |= tcell.AttrReverse
			}
		}

		rows = append(rows, row)
	}
	s.layout.GetTable().SetRows(rows, sortColumn)

	// Update the details view with the first item in the list
	if len(*data) > 0 && scrollToTop {
		s.layout.GetTable().View().Select(1, 0)
		s.layout.GetTable().View().ScrollToBeginning()
		pkg := &(*data)[0]
		vulns, _ := s.vulnsService.GetCachedVulns(pkg.Name)
		s.layout.GetDetails().SetContent(pkg, vulns)
	} else if len(*data) == 0 {
		s.layout.GetDetails().SetContent(nil, nil)
	}

	// Update the filter counter
	// In Brewfile mode, show total Brewfile packages instead of all packages
	// Total is what search starts from: the Brewfile's packages, or those
	// available on this OS.
	s.layout.GetSearch().UpdateCounter(s.availableTotal, len(*s.filteredPackages))
}

// typeLetter returns the one-letter type indicator for a package type.
func typeLetter(t models.PackageType) string {
	switch t {
	case models.PackageTypeCask:
		return "C"
	case models.PackageTypeFlatpak:
		return "P"
	case models.PackageTypeMas:
		return "M"
	default:
		return "F"
	}
}

// rankText formats a 90 day analytics rank; 0 means unranked.
func rankText(rank int) string {
	if rank <= 0 {
		return ""
	}
	return fmt.Sprintf("%d", rank)
}

// setSeen flags pkgs as seen in the loaded package lists and redraws.
func (s *AppService) setSeen(pkgs []models.Package) {
	keys := map[string]bool{}
	for i := range pkgs {
		keys[seenKey(&pkgs[i])] = true
	}
	s.mu.Lock()
	for _, list := range []*[]models.Package{s.packages, s.brewfilePackages} {
		if list == nil {
			continue
		}
		for i := range *list {
			if p := &(*list)[i]; p.New && keys[seenKey(p)] {
				p.Seen = true
			}
		}
	}
	s.mu.Unlock()
	s.search(s.layout.GetSearch().Field().GetText(), false)
	s.refreshDetails()
}
