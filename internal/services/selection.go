package services

import (
	"fmt"
	"sync"

	"bbrew/internal/models"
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
	table := s.layout.GetTable()
	for i := range *s.appService.filteredPackages {
		table.SetSelected(i, false)
	}
	s.layout.GetNotifier().ShowSuccess("Selection cleared")
	return true
}

func (s *InputService) showSelectionCount() {
	n := s.appService.selection.len()
	switch n {
	case 0:
		s.layout.GetNotifier().ShowSuccess("Nothing selected")
	case 1:
		s.layout.GetNotifier().ShowSuccess("1 package selected")
	default:
		s.layout.GetNotifier().ShowSuccess(fmt.Sprintf("%d packages selected", n))
	}
}
