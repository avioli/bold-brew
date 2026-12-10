package services

import (
	"fmt"
	"os"
	"strings"

	"bbrew/internal/models"
	"bbrew/internal/ui/components"
)

// nothingToClean says why brew cleanup has nothing to do for p, as far as
// the disk scan knows: no downloads and no old versions. Before a scan has
// finished it lets everything through.
func (s *InputService) nothingToClean(p *models.Package) string {
	du := s.appService.diskUsage
	if du == nil {
		return ""
	}
	if _, scanned := du.Totals(); !scanned {
		return ""
	}
	if u := du.Get(p.Type, p.Name); u == nil || (u.Cache == 0 && u.Old == 0) {
		return "nothing to clean"
	}
	return ""
}

// freedLine describes what cleaning pkgs frees, e.g. "Frees 35M: 35M of
// downloads", or "" when the disk scan knows nothing about them.
func (s *InputService) freedLine(pkgs []models.Package) string {
	du := s.appService.diskUsage
	if du == nil {
		return ""
	}
	var cache, old int64
	for _, p := range pkgs {
		if u := du.Get(p.Type, p.Name); u != nil {
			cache += u.Cache
			old += u.Old
		}
	}
	return freedText(cache, old)
}

func freedText(cache, old int64) string {
	var parts []string
	if cache > 0 {
		parts = append(parts, components.FormatBytes(cache)+" of downloads")
	}
	if old > 0 {
		parts = append(parts, components.FormatBytes(old)+" of old versions")
	}
	if len(parts) == 0 {
		return ""
	}
	return fmt.Sprintf("Frees up to %s: %s", components.FormatBytes(cache+old), strings.Join(parts, ", "))
}

// cleanupMaxAgeDays is how old a download must be for a plain brew cleanup
// to remove it whatever its version (HOMEBREW_CLEANUP_MAX_AGE_DAYS).
func cleanupMaxAgeDays() string {
	if v := strings.TrimSpace(os.Getenv("HOMEBREW_CLEANUP_MAX_AGE_DAYS")); v != "" {
		return v
	}
	return "120"
}

// handleCleanupAllEvent offers brew cleanup, or brew cleanup --prune=all,
// for everything.
func (s *InputService) handleCleanupAllEvent() {
	text := "Clean up Homebrew?\n\n" +
		"brew cleanup: removes old versions of installed formulae, and downloads that are out of date or older than " +
		cleanupMaxAgeDays() + " days.\n\n" +
		"Every download: brew cleanup --prune=all, which also removes all other downloads."
	if totals, scanned := s.appService.diskUsage.Totals(); scanned {
		text += fmt.Sprintf("\n\nThe download cache holds %s; old versions take %s.",
			components.FormatBytes(totals.Cache), components.FormatBytes(totals.Old))
	}
	modal := s.layout.GetModal().BuildChoice(text, []string{"brew cleanup", "Every download", "Cancel"}, func(i int) {
		s.closeModal()
		switch i {
		case 0:
			s.runCleanupAll([]string{"cleanup"})
		case 1:
			s.runCleanupAll([]string{"cleanup", "--prune=all"})
		}
	})
	s.appService.app.SetRoot(modal, true)
}

// runCleanupAll runs a brew cleanup for everything, then measures disk
// usage again.
func (s *InputService) runCleanupAll(args []string) {
	cmdline := "brew " + strings.Join(args, " ")
	s.layout.GetOutput().Clear()
	s.layout.GetNotifier().ShowWarning("Running " + cmdline + "...")
	go func() {
		err := ExecuteCommand(brewCommand(args...), s.outputWriter()) // #nosec G204
		s.appService.app.QueueUpdateDraw(func() {
			if err != nil {
				s.layout.GetNotifier().ShowError(fmt.Sprintf("%s failed: %v (see Log)", cmdline, err))
				return
			}
			s.layout.GetNotifier().ShowSuccess("Cleaned up: " + cmdline)
		})
		s.appService.startDiskScan()
	}()
}
