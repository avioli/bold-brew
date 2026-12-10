package services

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"bbrew/internal/config"
	"bbrew/internal/models"
	"bbrew/internal/ui/components"
)

// startDiskScan measures disk usage in the background. The table (sizes,
// size sort) and the details panel refresh as packages are measured, and
// the totals are reported at the end.
// A scan started while another runs replaces it.
func (s *AppService) startDiskScan() {
	if !config.Get().Startup.DiskScan {
		return
	}
	s.mu.RLock()
	pkgs := make([]models.Package, len(*s.packages))
	copy(pkgs, *s.packages)
	s.mu.RUnlock()

	installed := 0
	for i := range pkgs {
		if pkgs[i].LocallyInstalled {
			installed++
		}
	}
	var measured atomic.Int32
	gen := s.diskScanGen.Add(1)
	s.activity.set("disk", fmt.Sprintf("disk 0/%d", installed))
	refresh := func() {
		s.search(s.layout.GetSearch().Field().GetText(), false)
		s.refreshDetails()
	}

	// Show sizes as they come in, redrawing at most every
	// diskRefreshInterval, and never queueing a redraw while one is pending.
	var last time.Time
	var pending atomic.Bool
	progress := func() {
		measured.Add(1)
		if time.Since(last) < diskRefreshInterval || !pending.CompareAndSwap(false, true) {
			return
		}
		last = time.Now()
		if s.diskScanGen.Load() == gen {
			s.activity.set("disk", fmt.Sprintf("disk %d/%d", measured.Load(), installed))
		}
		s.app.QueueUpdateDraw(func() {
			refresh()
			pending.Store(false)
		})
	}

	go func() {
		ok := s.diskUsage.Scan(pkgs, progress)
		if s.diskScanGen.Load() == gen {
			s.activity.done("disk") // a newer scan shows its own
		}
		if !ok {
			return
		}
		totals, _ := s.diskUsage.Totals()
		s.app.QueueUpdateDraw(func() {
			refresh()
			s.layout.GetNotifier().ShowInfo(diskTotalsMessage(totals))
		})
	}()
}

// startScanSome measures the download cache and pkgs again in the
// background (see DiskUsageService.ScanSome), then redraws. Nothing to
// measure: nothing done.
func (s *AppService) startScanSome(pkgs []models.Package) {
	if !config.Get().Startup.DiskScan || len(pkgs) == 0 {
		return
	}
	go func() {
		s.activity.set("disk-some", "disk")
		s.diskUsage.ScanSome(pkgs)
		s.activity.done("disk-some")
		s.app.QueueUpdateDraw(func() {
			s.search(s.layout.GetSearch().Field().GetText(), false)
			s.refreshDetails()
		})
	}()
}

// installedFingerprints records, by usageKey, what is installed of each
// package: "" when nothing, otherwise its installed versions.
func installedFingerprints(pkgs []models.Package) map[string]string {
	fp := make(map[string]string, len(pkgs))
	for i := range pkgs {
		p := &pkgs[i]
		if !p.LocallyInstalled {
			continue
		}
		v := "installed"
		switch {
		case p.Formula != nil:
			var vs []string
			for _, in := range p.Formula.Installed {
				vs = append(vs, in.Version)
			}
			v = strings.Join(vs, ",")
		case p.Cask != nil && p.Cask.Installed != nil:
			v = *p.Cask.Installed
		}
		fp[usageKey(p.Type, p.Name)] = v
	}
	return fp
}

// changedPackages returns the packages of after whose installed state
// differs from the fingerprints before: installed, removed, updated.
func changedPackages(before map[string]string, after []models.Package) []models.Package {
	now := installedFingerprints(after)
	var changed []models.Package
	for i := range after {
		k := usageKey(after[i].Type, after[i].Name)
		if before[k] != now[k] {
			changed = append(changed, after[i])
		}
	}
	return changed
}

// diskRefreshInterval is how often the table redraws while a disk scan runs.
const diskRefreshInterval = 400 * time.Millisecond

// refreshDetails redraws the details panel for the selected package.
func (s *AppService) refreshDetails() {
	row, _ := s.layout.GetTable().View().GetSelection()
	if row <= 0 || row-1 >= len(*s.filteredPackages) {
		return
	}
	pkg := &(*s.filteredPackages)[row-1]
	vulns, _ := s.vulnsService.GetCachedVulns(pkg.Name)
	s.layout.GetDetails().SetContent(pkg, vulns)
}

// installedSize is the measured installed size of a package, or 0.
func (s *AppService) installedSize(pkg models.Package) int64 {
	if !pkg.LocallyInstalled {
		return 0
	}
	if u := s.diskUsage.Get(pkg.Type, pkg.Name); u != nil {
		return u.Installed
	}
	return 0
}

// sizeText is the Size column: the installed size, empty when not installed
// or not measured yet.
func (s *AppService) sizeText(pkg models.Package) string {
	if n := s.installedSize(pkg); n > 0 {
		return components.FormatBytes(n)
	}
	return ""
}

// diskTotalsMessage summarises a scan for the status bar, leaving out what
// takes no space.
func diskTotalsMessage(t models.DiskTotals) string {
	var parts []string
	add := func(label string, n int64) {
		if n > 0 {
			parts = append(parts, label+" "+components.FormatBytes(n))
		}
	}
	add("formulae", t.Formulae)
	if t.Old > 0 && len(parts) > 0 {
		parts[0] += fmt.Sprintf(" (%s old)", components.FormatBytes(t.Old))
	}
	add("casks", t.Casks)
	add("cask app data", t.AppData)
	add("cache", t.Cache)
	add("flatpak", t.Flatpak)
	add("flatpak data", t.FlatpakData)
	add("flatpak runtimes", t.FlatpakRuntimes)
	msg := "Disk: 0B used"
	if len(parts) > 0 {
		msg = "Disk: " + strings.Join(parts, ", ")
	}
	if t.Unreadable > 0 {
		msg += fmt.Sprintf(" (%d unreadable)", t.Unreadable)
	}
	return msg
}
