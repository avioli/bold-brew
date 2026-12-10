package services

import (
	"fmt"
	"io"
	"strings"

	"bbrew/internal/models"
	"bbrew/internal/ui/components"
)

// actionMenuItems returns the entries of the a (actions) menu. Those above
// the separator act on the selected packages when there are any, and
// otherwise on the package under the cursor; those below ignore the selection.
// The checks say which items do not apply to the cursor package or the
// selection right now.
func (s *InputService) actionMenuItems() ([]menuItem, menuChecks) {
	checks := menuChecks{}
	sel := func(key rune, a selectionAction, single func()) func() {
		checks[key] = s.selectionCheck(a)
		return s.onSelection(a, single)
	}
	brewSimple := func(command, doing, done string, formulaOnly bool) brewActionSpec {
		return brewActionSpec{command: command, doing: doing, done: done,
			formulaOnly: formulaOnly, installedOnly: formulaOnly, typeFlag: !formulaOnly, refresh: formulaOnly}
	}
	single := func(spec brewActionSpec) func() { return func() { s.brewAction(spec) } }
	// formulaAction acts on installed formulae; state says why one is
	// already done (pinned, linked...), or "".
	formulaAction := func(key rune, command, verb, past, doing, done string, state func(f *models.Formula) string) func() {
		return sel(key, selectionAction{
			verb: verb, past: past, doing: doing, done: done,
			skip: func(p *models.Package) string {
				if r := installedFormula(p); r != "" {
					return r
				}
				return state(p.Formula)
			},
			brew: []string{command}, refresh: true,
		}, single(brewSimple(command, doing, done, true)))
	}
	unless := func(cond func(f *models.Formula) bool, why string) func(f *models.Formula) string {
		return func(f *models.Formula) string {
			if f != nil && cond(f) {
				return why
			}
			return ""
		}
	}
	pinned := func(f *models.Formula) bool { return f.Pinned }
	linked := func(f *models.Formula) bool { return f.LinkedKeg != "" }
	not := func(c func(f *models.Formula) bool) func(f *models.Formula) bool {
		return func(f *models.Formula) bool { return !c(f) }
	}
	service := func(key rune, command, verb, past, doing, done string) func() {
		return sel(key, selectionAction{
			verb: verb, past: past, doing: doing, done: done,
			skip: func(p *models.Package) string {
				if p.Type != models.PackageTypeFormula || p.Formula == nil || p.Formula.Service == nil {
					return "no service"
				}
				return notInstalled(p)
			},
			brew: []string{"services", command}, perPackage: true,
		}, func() { s.serviceAction(command, doing, done) })
	}

	// brew cleanup --prune=all NAME removes every download of NAME, also
	// the current version's, and old versions of an installed formula.
	cleanup := selectionAction{
		verb: "clean up", past: "cleaned up", doing: "Cleaning up", done: "Cleaned up",
		skip:  s.nothingToClean,
		brew:  []string{"cleanup", "--prune=all"},
		freed: true, rescan: true,
	}
	items := []menuItem{
		{'i', "Install", sel('i', selectionAction{
			verb: "install", past: "installed", doing: "Installing", done: "Installed",
			skip: func(p *models.Package) string {
				if p.LocallyInstalled {
					return "already installed"
				}
				return ""
			},
			brew: []string{"install"}, typeFlag: true,
			flatpak: func(p models.Package, w io.Writer) error { return s.flatpakService.InstallPackage(p, w) },
			mas:     func(p models.Package, w io.Writer) error { return s.appService.masService.InstallApp(p, w) },
			release: true, refresh: true,
		}, s.handleInstallPackageEvent)},
		{'u', "Update", sel('u', selectionAction{
			verb: "update", past: "updated", doing: "Updating", done: "Updated",
			skip: func(p *models.Package) string {
				if r := notInstalled(p); r != "" {
					return r
				}
				if !p.Outdated && p.Type != models.PackageTypeFlatpak {
					return "up to date"
				}
				return ""
			},
			brew: []string{"upgrade"}, typeFlag: true,
			flatpak: func(p models.Package, w io.Writer) error { return s.flatpakService.UpdatePackage(p, w) },
			release: true, refresh: true,
		}, s.handleUpdatePackageEvent)},
		{'r', "Remove (uninstall)", sel('r', selectionAction{
			verb: "remove", past: "removed", doing: "Removing", done: "Removed", danger: "Uninstall",
			skip: notInstalled, brew: []string{"uninstall"}, typeFlag: true,
			flatpak: func(p models.Package, w io.Writer) error { return s.flatpakService.RemovePackage(p, w) },
			mas:     func(p models.Package, w io.Writer) error { return s.appService.masService.RemoveApp(p, w) },
			refresh: true,
		}, s.handleRemovePackageEvent)},
		{'I', "Reinstall", sel('I', selectionAction{
			verb: "reinstall", past: "reinstalled", doing: "Reinstalling", done: "Reinstalled",
			skip: notInstalled, brew: []string{"reinstall"}, typeFlag: true, refresh: true,
		}, s.handleReinstallEvent)},
		{'F', "Fetch (download only)", sel('F', selectionAction{
			verb: "fetch", past: "fetched", doing: "Fetching", done: "Fetched",
			brew: []string{"fetch"}, typeFlag: true, sizes: true, rescan: true,
		}, s.handleFetchEvent)},
		{'p', "Pin (exclude from Update all)", formulaAction('p', "pin", "pin", "pinned", "Pinning", "Pinned", unless(pinned, "already pinned"))},
		{'P', "Unpin", formulaAction('P', "unpin", "unpin", "unpinned", "Unpinning", "Unpinned", unless(not(pinned), "not pinned"))},
		{'l', "Link", formulaAction('l', "link", "link", "linked", "Linking", "Linked", unless(linked, "already linked"))},
		{'L', "Unlink", formulaAction('L', "unlink", "unlink", "unlinked", "Unlinking", "Unlinked", unless(not(linked), "not linked"))},
		{'s', "Start service", service('s', "start", "start", "started", "Starting", "Started")},
		{'S', "Stop service", service('S', "stop", "stop", "stopped", "Stopping", "Stopped")},
		{'T', "Restart service", service('T', "restart", "restart", "restarted", "Restarting", "Restarted")},
		{'v', "Vulnerability scan", sel('v', selectionAction{
			verb: "scan", past: "scanned", doing: "Scanning", done: "Scanned",
			skip: func(p *models.Package) string {
				if p.Type != models.PackageTypeFormula {
					return "not a formula"
				}
				return ""
			},
			run: s.scanVulns,
		}, s.handleVulnScanEvent)},
		{'c', "Clean up downloads and old versions", sel('c', cleanup, func() {
			if p := s.selectedBrewPackage("brew cleanup"); p != nil {
				s.confirmSelection(cleanup, []models.Package{*p})
			}
		})},
		{'e', "Export to a Brewfile: the selection, or all installed", s.handleExportEvent},
		// Global actions: they ignore the selection.
		menuSeparator,
		{'U', "Update all outdated", s.handleUpdateAllPackagesEvent},
		{'C', "Clean up all: brew cleanup, or every download", s.handleCleanupAllEvent},
		{'f', "Refresh now: brew update and the package lists", s.handleRefreshNowEvent},
		{'w', "Caught up on New: hide what is new so far", s.handleCaughtUpEvent},
		{'W', "Forget the caught-up mark", s.handleForgetCaughtUpEvent},
	}
	// Actions that run brew on packages wait for the one running to finish:
	// two at once fight over Homebrew's locks and share the Log.
	for i, item := range items {
		if strings.ContainsRune("iurIFpPlLsSTvcUC", item.key) {
			action := item.action
			items[i].action = func() {
				if !s.busy() {
					action()
				}
			}
		}
	}
	checks['U'] = func() string {
		for _, p := range *s.appService.packages {
			if p.Outdated && p.LocallyInstalled {
				return ""
			}
		}
		return "nothing outdated"
	}
	checks['W'] = func() string {
		if defaultNewTracker.caughtUp().IsZero() {
			return "no mark set"
		}
		return ""
	}
	return items, checks
}

// selectionCheck says why a does not apply: to the package under the
// cursor when nothing is selected, or to any of the selected packages.
// When some selected packages apply, the action runs and offers to
// unselect the rest.
func (s *InputService) selectionCheck(a selectionAction) func() string {
	return func() string {
		if s.appService.selection.len() == 0 {
			p := s.selectedPackage()
			if p == nil {
				return "no package"
			}
			return a.reason(p)
		}
		common := ""
		for i, p := range s.appService.selectedPackages() {
			r := a.reason(&p)
			if r == "" {
				return ""
			}
			if i == 0 {
				common = r
			} else if r != common {
				common = "not for any selected"
			}
		}
		if common != "not for any selected" {
			common = "all selected: " + common
		}
		return common
	}
}

// busy reports whether a command bbrew started is still running, and if so
// says which in the status line.
func (s *InputService) busy() bool {
	cmds := RunningCommands()
	if len(cmds) == 0 {
		return false
	}
	s.layout.GetNotifier().ShowWarning(fmt.Sprintf("Still running: %s (wait for it, or Q twice to stop it)", cmds[0]))
	return true
}

// actionMenuHelp lists the a menu for the help screen.
func (s *InputService) actionMenuHelp() components.HelpSection {
	section := components.HelpSection{Title: "ACTIONS MENU (a, then...)"}
	items, _ := s.actionMenuItems()
	for _, item := range items {
		if item.isSeparator() {
			continue
		}
		section.Keys = append(section.Keys, components.HelpKey{Keys: "a" + string(item.key), Description: item.label})
	}
	return section
}

// handleActionMenuEvent opens the a menu.
func (s *InputService) handleActionMenuEvent() {
	title := " Actions "
	if n := s.appService.selection.len(); n > 0 {
		title = fmt.Sprintf(" Actions: %d selected ", n)
	}
	items, checks := s.actionMenuItems()
	s.showMenuChecked(title, items, checks)
}

// handleRefreshNowEvent runs a refresh in the background.
func (s *InputService) handleRefreshNowEvent() {
	if s.appService.refreshing.Load() {
		s.layout.GetNotifier().ShowWarning("A refresh is already running")
		return
	}
	go s.appService.refreshAll(true)
}

// handleCaughtUpEvent sets the caught-up mark to now, after confirmation:
// the New filter then shows only packages that arrive later.
func (s *InputService) handleCaughtUpEvent() {
	n := 0
	for _, p := range *s.appService.packages {
		if p.New {
			n++
		}
	}
	if n == 0 {
		s.setCaughtUp(true, "Caught up: nothing is new right now")
		return
	}
	text := fmt.Sprintf("Hide the %d new packages from New?\n\nOnly packages that arrive from now on will show. aW brings back the usual window.", n)
	s.confirmAction(text, func() {
		s.closeModal()
		s.setCaughtUp(true, fmt.Sprintf("Caught up: %d packages no longer new", n))
	})
}

// handleForgetCaughtUpEvent clears the caught-up mark, so New uses
// new.window_days and new.since_last_visit again.
func (s *InputService) handleForgetCaughtUpEvent() {
	if defaultNewTracker.caughtUp().IsZero() {
		s.layout.GetNotifier().ShowWarning("No caught-up mark is set")
		return
	}
	s.setCaughtUp(false, "Caught-up mark cleared: New uses the usual window")
}

// setCaughtUp sets or clears the mark, then reloads the package list.
func (s *InputService) setCaughtUp(on bool, done string) {
	defaultNewTracker.setCaughtUp(on)
	go func() {
		s.appService.forceRefreshResults()
		s.appService.app.QueueUpdateDraw(func() {
			s.updateFilterUI()
			s.layout.GetNotifier().ShowSuccess(done)
		})
	}()
}

// brewActionSpec describes a simple brew command run on the selected package.
type brewActionSpec struct {
	command     string   // brew subcommand
	extra       []string // arguments before the package name
	doing, done string   // "Pinning", "Pinned"
	typeFlag    bool     // pass --formula/--cask
	formulaOnly bool
	// installedOnly requires the package to be installed.
	installedOnly bool
	// refresh reloads package data afterwards (state shown in the UI changed).
	refresh bool
	// rescan measures disk usage again afterwards (the download cache grew).
	rescan bool
}

// brewAction runs a brew command on the selected package, streaming output
// to the Log and reporting the result in the status line.
func (s *InputService) brewAction(spec brewActionSpec) {
	pkg := s.selectedBrewPackage("brew " + spec.command)
	if pkg == nil {
		return
	}
	if spec.formulaOnly && pkg.Type != models.PackageTypeFormula {
		s.layout.GetNotifier().ShowWarning(fmt.Sprintf("brew %s only works for formulae", spec.command))
		return
	}
	if spec.installedOnly && !pkg.LocallyInstalled {
		s.layout.GetNotifier().ShowWarning(fmt.Sprintf("%s is not installed", pkg.Label()))
		return
	}

	args := append([]string{spec.command}, spec.extra...)
	if spec.typeFlag {
		args = append(args, brewTypeFlag(pkg))
	}
	args = append(args, pkg.Name)

	name := pkg.Label()
	s.layout.GetOutput().Clear()
	s.layout.GetNotifier().ShowWarning(fmt.Sprintf("%s %s...", spec.doing, name))
	go func() {
		err := ExecuteCommand(brewCommand(args...), s.outputWriter()) // #nosec G204
		s.appService.app.QueueUpdateDraw(func() {
			if err != nil {
				s.layout.GetNotifier().ShowError(fmt.Sprintf("brew %s %s failed: %v", spec.command, name, err))
				return
			}
			s.layout.GetNotifier().ShowSuccess(fmt.Sprintf("%s %s", spec.done, name))
		})
		if err == nil && spec.refresh {
			s.appService.forceRefreshResults()
		}
		if err == nil && spec.rescan {
			logCachePaths([]models.Package{*pkg}, s.outputWriter())
			s.appService.startScanSome([]models.Package{*pkg})
		}
	}()
}

// logCachePaths writes where Homebrew keeps the downloads of pkgs to w,
// as `brew --cache` reports them (one call for formulae, one for casks).
func logCachePaths(pkgs []models.Package, w io.Writer) {
	byFlag := map[string][]string{}
	for _, p := range pkgs {
		if isBrewPackage(&p) {
			byFlag[brewTypeFlag(&p)] = append(byFlag[brewTypeFlag(&p)], p.Name)
		}
	}
	var paths []string
	for _, flag := range []string{"--formula", "--cask"} {
		if names := byFlag[flag]; len(names) > 0 {
			out, err := brewCommand(append([]string{"--cache", flag}, names...)...).Output() // #nosec G204
			if text := strings.TrimSpace(string(out)); err == nil && text != "" {
				paths = append(paths, strings.Split(text, "\n")...) // one a line; paths may hold spaces
			}
		}
	}
	if len(paths) > 0 {
		_, _ = fmt.Fprintf(w, "\nDownloaded to:\n  %s\n", strings.Join(paths, "\n  "))
	}
}

// handleFetchEvent downloads the package under the cursor, after
// confirming with its download size when it is known.
func (s *InputService) handleFetchEvent() {
	pkg := s.selectedBrewPackage("brew fetch")
	if pkg == nil {
		return
	}
	p := *pkg
	s.withReleaseInfo([]models.Package{p}, "Checking the download size...", func() {
		question := fmt.Sprintf("Fetch %s (download without installing)?", p.Label())
		if line := s.downloadSizeLine([]models.Package{p}); line != "" {
			question += "\n\n" + line
		}
		s.confirmAction(question, func() {
			s.closeModal()
			s.brewAction(brewActionSpec{command: "fetch", doing: "Fetching", done: "Fetched", typeFlag: true, rescan: true})
		})
	})
}

// serviceAction runs brew services start|stop|restart on the selected
// formula, if it defines a service.
func (s *InputService) serviceAction(command, doing, done string) {
	pkg := s.selectedPackage()
	if pkg == nil {
		return
	}
	if pkg.Formula == nil || pkg.Formula.Service == nil {
		s.layout.GetNotifier().ShowWarning(fmt.Sprintf("%s does not define a service", pkg.Label()))
		return
	}
	s.brewAction(brewActionSpec{
		command: "services", extra: []string{command}, doing: doing + " service", done: done + " service",
		formulaOnly: true, installedOnly: true,
	})
}

// handleReinstallEvent reinstalls the selected package after confirmation.
func (s *InputService) handleReinstallEvent() {
	pkg := s.selectedBrewPackage("brew reinstall")
	if pkg == nil {
		return
	}
	if !pkg.LocallyInstalled {
		s.layout.GetNotifier().ShowWarning(fmt.Sprintf("%s is not installed", pkg.Label()))
		return
	}
	s.confirmAction(fmt.Sprintf("Are you sure you want to reinstall the package: %s?", pkg.Label()), func() {
		s.closeModal()
		s.brewAction(brewActionSpec{command: "reinstall", doing: "Reinstalling", done: "Reinstalled", typeFlag: true, refresh: true})
	})
}

// scanVulns runs brew vulns on one formula for a batch scan, writing a
// one-line summary to the Log after brew's own output.
func (s *InputService) scanVulns(p models.Package, w io.Writer) error {
	if !s.appService.vulnsService.IsAvailable() {
		return errVulnsUnavailable
	}
	vulns, err := s.appService.vulnsService.ScanPackage(p.Name, w)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(w, "%s: %d vulnerabilit%s found\n", p.Name, len(vulns), pluralY(len(vulns)))
	return nil
}
