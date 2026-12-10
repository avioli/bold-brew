package services

import (
	"fmt"
	"io"
	"strings"
	"sync"

	"bbrew/internal/models"
)

// selectedPackages returns the selected packages, wherever they are in the
// list (not only those shown).
func (s *AppService) selectedPackages() []models.Package {
	if s.selection.len() == 0 {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []models.Package
	seen := map[string]bool{}
	add := func(list *[]models.Package) {
		if list == nil {
			return
		}
		for i := range *list {
			p := &(*list)[i]
			if k := selectionKey(p); !seen[k] && s.selection.has(p) {
				seen[k] = true
				out = append(out, *p)
			}
		}
	}
	add(s.packages)
	if s.IsBrewfileMode() {
		add(s.brewfilePackages)
	}
	return out
}

// selectionAction describes an action of the a menu run on the selection.
type selectionAction struct {
	verb        string // "install", as in "can't be installed"
	past        string // "installed"
	doing, done string // "Installing", "Installed"

	// skip returns why p cannot take part, or "".
	skip func(p *models.Package) string

	// brew is the brew subcommand and flags for formulae and casks; empty
	// when Homebrew packages are not supported.
	brew []string
	// typeFlag runs formulae and casks as two commands, with --formula and
	// --cask, so that names are not mistaken for one another.
	typeFlag bool
	// perPackage runs the brew command once for each package, in turn
	// (brew services takes a single name).
	perPackage bool
	// run, when set, replaces the brew command for each Homebrew package.
	run func(p models.Package, w io.Writer) error

	flatpak func(p models.Package, w io.Writer) error // nil: not supported
	mas     func(p models.Package, w io.Writer) error // nil: not supported

	// danger, when set, labels the confirm button of an action that is hard
	// to undo, which is then shown in the error colour.
	danger string
	// sizes adds the download size to the confirmation.
	sizes bool
	// rescan measures disk usage again afterwards.
	rescan bool
	// freed adds the disk space to be freed (downloads, old versions) to
	// the confirmation.
	freed bool
	// release warns about versions published within recent_hours.
	release bool
	// refresh reloads package data afterwards.
	refresh bool
}

// reason returns why p cannot take part in a, or "".
func (a selectionAction) reason(p *models.Package) string {
	switch p.Type {
	case models.PackageTypeFlatpak:
		if a.flatpak == nil {
			return "Flatpak"
		}
	case models.PackageTypeMas:
		if a.mas == nil {
			return "App Store app"
		}
	default:
		if len(a.brew) == 0 && a.run == nil {
			return "Homebrew package"
		}
	}
	if a.skip != nil {
		return a.skip(p)
	}
	return ""
}

// onSelection returns an a menu action: a on the selection when there is
// one, otherwise single on the package under the cursor.
func (s *InputService) onSelection(a selectionAction, single func()) func() {
	return func() {
		if s.appService.selection.len() == 0 {
			single()
			return
		}
		s.runOnSelection(a)
	}
}

// maxListed is how many names a confirmation lists before "and N more".
const maxListed = 12

func nameList(pkgs []models.Package) string {
	names := make([]string, 0, min(len(pkgs), maxListed))
	for i, p := range pkgs {
		if i == maxListed {
			break
		}
		names = append(names, p.Label())
	}
	list := strings.Join(names, ", ")
	if more := len(pkgs) - len(names); more > 0 {
		list += fmt.Sprintf(" and %d more", more)
	}
	return list
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// runOnSelection checks the selection against a, offers to unselect the
// packages it cannot act on, confirms and runs it.
func (s *InputService) runOnSelection(a selectionAction) {
	var do, skipped []models.Package
	var reasons []string // in order of first appearance
	byReason := map[string][]models.Package{}
	for _, p := range s.appService.selectedPackages() {
		r := a.reason(&p)
		if r == "" {
			do = append(do, p)
			continue
		}
		if _, ok := byReason[r]; !ok {
			reasons = append(reasons, r)
		}
		byReason[r] = append(byReason[r], p)
		skipped = append(skipped, p)
	}

	var why strings.Builder
	for _, r := range reasons {
		fmt.Fprintf(&why, "\n%s: %s", r, nameList(byReason[r]))
	}
	if len(do) == 0 {
		subject := "The selected package cannot"
		if len(skipped) > 1 {
			subject = "The selected packages cannot"
		}
		s.showNotice(fmt.Sprintf("%s be %s:\n%s", subject, a.past, why.String()))
		return
	}

	proceed := func() { s.confirmSelection(a, do) }
	if len(skipped) == 0 {
		proceed()
		return
	}
	them := "them"
	if len(skipped) == 1 {
		them = "it"
	}
	text := fmt.Sprintf("%s of the selected can't be %s:\n%s\n\nUnselect %s and %s the other %d?",
		plural(len(skipped), "package", "packages"), a.past, why.String(), them, a.verb, len(do))
	s.showModal(text, func() {
		table := s.layout.GetTable()
		unselect := map[string]bool{}
		for i := range skipped {
			s.appService.selection.set(&skipped[i], false)
			unselect[selectionKey(&skipped[i])] = true
		}
		for i, p := range *s.appService.filteredPackages {
			if unselect[selectionKey(&p)] {
				table.SetSelected(i, false)
			}
		}
		s.layout.SetSelectedCount(s.appService.selection.len())
		s.closeModal()
		proceed()
	}, s.closeModal)
}

// confirmSelection asks before running a on pkgs. Recent versions are
// always asked about, with a warning; otherwise it asks unless
// actions.confirm is off.
func (s *InputService) confirmSelection(a selectionAction, pkgs []models.Package) {
	question := fmt.Sprintf("%s %s?\n\n%s",
		strings.ToUpper(a.verb[:1])+a.verb[1:], plural(len(pkgs), "package", "packages"), nameList(pkgs))
	run := func() { s.executeSelection(a, pkgs) }
	if a.freed {
		if line := s.freedLine(pkgs); line != "" {
			question += "\n\n" + line
		}
	}
	if a.sizes {
		s.withReleaseInfo(pkgs, "Checking download sizes...", func() {
			if line := s.downloadSizeLine(pkgs); line != "" {
				question += "\n\n" + line
			}
			s.confirmAction(question, run)
		})
		return
	}
	if a.danger != "" {
		s.confirmDanger(question, a.danger, run)
		return
	}
	if !a.release {
		s.confirmAction(question, run)
		return
	}
	var brew []models.Package
	for _, p := range pkgs {
		if isBrewPackage(&p) {
			brew = append(brew, p)
		}
	}
	s.withRecentReleases(brew, func(recent []models.Package) {
		if len(recent) > 0 {
			s.showModal(question+"\n\n"+s.recentWarning(recent)+"\n\n"+
				strings.ToUpper(a.verb[:1])+a.verb[1:]+" anyway?", run, s.closeModal)
			return
		}
		s.confirmAction(question, run)
	})
}

// executeSelection runs a on pkgs in the background, streaming output to
// the Log. The selection is cleared when every step succeeds.
func (s *InputService) executeSelection(a selectionAction, pkgs []models.Package) {
	s.closeModal()
	s.layout.GetOutput().Clear()
	marks := &failureMarks{}
	out := io.MultiWriter(s.outputWriter(), marks)
	notify := func(f func()) { s.appService.app.QueueUpdateDraw(f) }

	type step struct {
		label string
		run   func() error
	}
	var steps []step
	var formulae, casks []string
	for _, p := range pkgs {
		switch {
		case p.Type == models.PackageTypeFlatpak:
			steps = append(steps, step{p.Label(), func() error { return a.flatpak(p, out) }})
		case p.Type == models.PackageTypeMas:
			steps = append(steps, step{p.Label(), func() error { return a.mas(p, out) }})
		case a.run != nil:
			steps = append(steps, step{p.Label(), func() error { return a.run(p, out) }})
		case a.perPackage:
			args := append(append([]string{}, a.brew...), p.Name)
			steps = append(steps, step{p.Label(), func() error {
				return ExecuteCommand(brewCommand(args...), out) // #nosec G204
			}})
		case p.Type == models.PackageTypeCask:
			casks = append(casks, p.Name)
		default:
			formulae = append(formulae, p.Name)
		}
	}
	brewStep := func(flag string, names []string) step {
		args := append([]string{}, a.brew...)
		if a.typeFlag {
			args = append(args, flag)
		}
		args = append(args, names...)
		return step{strings.Join(names, " "), func() error {
			return ExecuteCommand(brewCommand(args...), out) // #nosec G204
		}}
	}
	switch {
	case a.typeFlag:
		var brewSteps []step
		if len(formulae) > 0 {
			brewSteps = append(brewSteps, brewStep("--formula", formulae))
		}
		if len(casks) > 0 {
			brewSteps = append(brewSteps, brewStep("--cask", casks))
		}
		steps = append(brewSteps, steps...)
	case len(formulae)+len(casks) > 0:
		steps = append([]step{brewStep("", append(formulae, casks...))}, steps...)
	}

	total := len(pkgs)
	go func() {
		var failed []string
		for i, st := range steps {
			notify(func() {
				msg := fmt.Sprintf("%s %s...", a.doing, plural(total, "package", "packages"))
				if len(steps) > 1 {
					msg = fmt.Sprintf("[%d/%d] %s %s...", i+1, len(steps), a.doing, st.label)
				}
				s.layout.GetNotifier().ShowWarning(msg)
			})
			if len(steps) > 1 {
				_, _ = fmt.Fprintf(out, "\n[%d/%d] %s %s\n", i+1, len(steps), a.doing, st.label)
			}
			if err := st.run(); err != nil {
				if names := marks.take(); len(names) > 0 {
					failed = append(failed, names...) // brew said which ones
				} else {
					failed = append(failed, st.label)
				}
				_, _ = fmt.Fprintf(out, "[ERROR] %s: %v\n", st.label, err)
			}
		}
		notify(func() {
			if len(failed) > 0 {
				s.layout.GetNotifier().ShowError(fmt.Sprintf("%s failed for %s (see Log)", a.doing, strings.Join(failed, ", ")))
				return
			}
			s.layout.GetNotifier().ShowSuccess(fmt.Sprintf("%s %s", a.done, plural(total, "package", "packages")))
			s.appService.selection.clear()
			s.layout.SetSelectedCount(0)
			table := s.layout.GetTable()
			for i := range *s.appService.filteredPackages {
				table.SetSelected(i, false)
			}
		})
		if a.refresh {
			s.appService.forceRefreshResults()
		}
		if a.rescan {
			logCachePaths(pkgs, out)
			s.appService.startScanSome(pkgs)
		}
	}()
}

// failureMarks collects the packages brew marks as failed in its output,
// lines like "✘ Cask 0-ad (0.28.0)", so that a command for several packages
// can report which of them failed.
type failureMarks struct {
	mu      sync.Mutex
	partial string
	names   []string
}

func (f *failureMarks) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	lines := strings.Split(f.partial+string(p), "\n")
	f.partial = lines[len(lines)-1]
	for _, line := range lines[:len(lines)-1] {
		// "✘ Cask 0-ad (0.28.0)", "✘ Bottle jq (1.8.1)"
		fields := strings.Fields(line)
		if len(fields) >= 3 && strings.HasPrefix(fields[0], "✘") {
			f.names = append(f.names, fields[2])
		}
	}
	return len(p), nil
}

// take returns the names collected so far and forgets them.
func (f *failureMarks) take() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	names := f.names
	f.names = nil
	return names
}

// Reasons a package cannot take part in an action.
func notInstalled(p *models.Package) string {
	if !p.LocallyInstalled {
		return "not installed"
	}
	return ""
}

func installedFormula(p *models.Package) string {
	if p.Type != models.PackageTypeFormula {
		return "cask"
	}
	return notInstalled(p)
}
