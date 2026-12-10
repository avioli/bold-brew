package services

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"bbrew/internal/config"
	"bbrew/internal/models"
	"bbrew/internal/ui/components"
)

func TestFailureMarks(t *testing.T) {
	f := &failureMarks{}
	for _, chunk := range []string{"==> Fetching 0-ad\n✔︎ Cask 010-editor (17.0.3)\n✘ Ca", "sk 0-ad (0.28.0)\nError: locked\n"} {
		_, _ = f.Write([]byte(chunk))
	}
	if got := f.take(); !reflect.DeepEqual(got, []string{"0-ad"}) {
		t.Fatalf("got %v", got)
	}
	if got := f.take(); got != nil {
		t.Fatalf("take forgets: %v", got)
	}
}

func TestActiveDownloadBytes(t *testing.T) {
	cache := t.TempDir()
	dl := filepath.Join(cache, "downloads")
	_ = os.MkdirAll(dl, 0o755)
	write := func(name string, size int, age time.Duration) {
		p := filepath.Join(dl, name)
		_ = os.WriteFile(p, make([]byte, size), 0o600)
		when := time.Now().Add(-age)
		_ = os.Chtimes(p, when, when)
	}
	write("a--x.dmg.incomplete", 100, 0)
	write("b--y.tar.gz.incomplete", 50, time.Minute) // stalled: not counted
	write("c--z.dmg", 1000, 0)                       // finished
	if n, ok := activeDownloadBytes(cache, time.Now()); !ok || n != 100 {
		t.Fatalf("got %d, %v", n, ok)
	}
	if _, ok := activeDownloadBytes(t.TempDir(), time.Now()); ok {
		t.Fatal("no downloads folder")
	}
}

func TestFetchConfirmShowsSize(t *testing.T) {
	config.Set(config.Default())
	calls := fakeBrew(t)
	s, _, screen := newSimUI(t)
	s.releaseAge.formulaDate = func(context.Context, *models.Formula) (releaseResult, error) {
		return releaseResult{time: time.Now().Add(-48 * time.Hour), size: 3 << 20}, nil
	}
	// Queue status messages as the app does, so that "Fetched jq" gets its
	// time before the disk scan's message.
	s.layout.GetNotifier().SetScheduler(func(f func()) { s.app.QueueUpdateDraw(f) })
	pkg := models.NewPackageFromFormula(testFormula("jq", "1.8.1", 0, 0))
	s.app.QueueUpdateDraw(func() {
		s.dataProvider = &stubData{pkgs: []models.Package{pkg}}
		*s.packages = []models.Package{pkg}
		*s.filteredPackages = []models.Package{pkg}
		s.setResults(s.filteredPackages, true)
	})
	waitFor(t, s.app, screen, "jq")
	screen.InjectKey(tcell.KeyRune, 'a', tcell.ModNone)
	waitFor(t, s.app, screen, "Fetch")
	screen.InjectKey(tcell.KeyRune, 'F', tcell.ModNone)
	waitFor(t, s.app, screen, "Download size: 3.0M")
	screen.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	waitCalls(t, calls, "fetch_--formula_jq")
	waitForWithin(t, s.app, screen, "Fetched jq", 2*components.MessageMinDuration)
}
