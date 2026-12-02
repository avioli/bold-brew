package services

import (
	"fmt"
	"sync"

	"bbrew/internal/models"
	"bbrew/internal/ui/components"
)

// selection is the set of packages marked for a batch action. It is keyed by
// type and name, so it survives searching, filtering and re-sorting.
type selection struct {
	mu   sync.Mutex
	keys map[string]bool
}

func selectionKey(p *models.Package) string {
	return string(p.Type) + ":" + p.Name
}

func (s *selection) has(p *models.Package) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.keys[selectionKey(p)]
}

// toggle flips p's selection and returns the new state.
func (s *selection) toggle(p *models.Package) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.keys == nil {
		s.keys = map[string]bool{}
	}
	k := selectionKey(p)
	if s.keys[k] {
		delete(s.keys, k)
		return false
	}
	s.keys[k] = true
	return true
}

func (s *selection) set(p *models.Package, on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.keys == nil {
		s.keys = map[string]bool{}
	}
	if on {
		s.keys[selectionKey(p)] = true
	} else {
		delete(s.keys, selectionKey(p))
	}
}

func (s *selection) len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.keys)
}

func (s *selection) clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys = nil
}

// toggleSelectedRow selects or unselects the package under the cursor and
// moves the cursor down, so holding Space marks a run of rows.
func (s *InputService) toggleSelectedRow() {
	table := s.layout.GetTable()
	row, _ := table.View().GetSelection()
	pkgs := *s.appService.filteredPackages
	if row <= 0 || row-1 >= len(pkgs) {
		return
	}
	sel := s.appService.selection.toggle(&pkgs[row-1])
	table.SetSelected(row-1, sel)
	if row < len(pkgs) {
		table.View().Select(row+1, 0)
	}
	s.showSelectionCount()
}

// clearSelection unselects everything; it reports whether there was anything
// to clear.
func (s *InputService) clearSelection() bool {
	if s.appService.selection.len() == 0 {
		return false
	}
	s.appService.selection.clear()
	s.layout.SetSelectedCount(0)
	table := s.layout.GetTable()
	for i := range *s.appService.filteredPackages {
		table.SetSelected(i, false)
	}
	s.layout.GetNotifier().ShowSuccess("Selection cleared")
	return true
}

func (s *InputService) showSelectionCount() {
	n := s.appService.selection.len()
	s.layout.SetSelectedCount(n)
	switch n {
	case 0:
		s.layout.GetNotifier().ShowSuccess("Nothing selected")
	case 1:
		s.layout.GetNotifier().ShowSuccess("1 package selected")
	default:
		s.layout.GetNotifier().ShowSuccess(fmt.Sprintf("%d packages selected", n))
	}
}

// selectMenuItems returns the entries of the v (select) menu. They work on
// the packages shown, so a filter or search narrows them first.
func (s *InputService) selectMenuItems() []menuItem {
	shown := func(p *models.Package) bool { return true }
	outdated := func(p *models.Package) bool { return p.LocallyInstalled && p.Outdated }
	leaves := func(p *models.Package) bool { return p.LocallyInstalled && p.InstalledOnRequest }
	recent := func(p *models.Package) bool {
		_, level := s.appService.releaseInfo(*p)
		return level != components.ReleaseOld
	}
	return []menuItem{
		{'a', "Select all shown", func() { s.selectWhere(shown) }},
		{'n', "Select none (Esc also clears)", func() { s.clearSelection() }},
		{'i', "Invert the selection of those shown", s.invertSelection},
		{'o', "Select outdated shown", func() { s.selectWhere(outdated) }},
		{'l', "Select leaves shown (installed on request)", func() { s.selectWhere(leaves) }},
		{'r', "Select recent versions shown", func() { s.selectWhere(recent) }},
	}
}

// selectMenuHelp lists the v menu for the help screen.
func (s *InputService) selectMenuHelp() components.HelpSection {
	section := components.HelpSection{Title: "SELECT MENU (v, then...)"}
	for _, item := range s.selectMenuItems() {
		section.Keys = append(section.Keys, components.HelpKey{Keys: "v" + string(item.key), Description: item.label})
	}
	return section
}

// handleSelectMenuEvent opens the v menu.
func (s *InputService) handleSelectMenuEvent() {
	s.showMenu(" Select ", s.selectMenuItems())
}

// selectWhere adds the shown packages matching match to the selection.
func (s *InputService) selectWhere(match func(*models.Package) bool) {
	table := s.layout.GetTable()
	pkgs := *s.appService.filteredPackages
	for i := range pkgs {
		if match(&pkgs[i]) {
			s.appService.selection.set(&pkgs[i], true)
			table.SetSelected(i, true)
		}
	}
	s.showSelectionCount()
}

// invertSelection flips the selection of every shown package.
func (s *InputService) invertSelection() {
	table := s.layout.GetTable()
	pkgs := *s.appService.filteredPackages
	for i := range pkgs {
		table.SetSelected(i, s.appService.selection.toggle(&pkgs[i]))
	}
	s.showSelectionCount()
}
