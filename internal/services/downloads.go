package services

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"bbrew/internal/ui/components"
)

// activeDownloadBytes sums Homebrew's partial downloads (*.incomplete in
// the downloads folder of its cache) written to within the last few
// seconds, and reports whether there are any.
func activeDownloadBytes(cache string, now time.Time) (int64, bool) {
	entries, err := os.ReadDir(filepath.Join(cache, "downloads"))
	if err != nil {
		return 0, false
	}
	var total int64
	found := false
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".incomplete") {
			continue
		}
		info, err := e.Info()
		if err != nil || now.Sub(info.ModTime()) > 5*time.Second {
			continue // left over from a download that stopped
		}
		total += info.Size()
		found = true
	}
	return total, found
}

// watchDownloads shows how much is downloaded after the in-progress status
// message ("Fetching 0-ad... 405 MB") while bbrew runs a command. It runs
// for the life of the app.
func (s *AppService) watchDownloads() {
	shown := false
	for range time.Tick(time.Second) {
		progress := ""
		if len(RunningCommands()) > 0 {
			if cache := getBrewDirs().Cache; cache != "" {
				if n, ok := activeDownloadBytes(cache, time.Now()); ok {
					progress = components.FormatBytes(n)
				}
			}
		}
		if progress == "" && !shown {
			continue
		}
		shown = progress != ""
		s.app.QueueUpdateDraw(func() { s.layout.GetNotifier().SetProgress(progress) })
	}
}
