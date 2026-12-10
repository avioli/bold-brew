package services

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"bbrew/internal/config"
	"bbrew/internal/models"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// run simulates one bbrew start at the given time.
func run(t *testing.T, state, cache string, at time.Time, cfg config.New) (map[string]bool, map[string]bool) {
	t.Helper()
	tr := &newTracker{path: state, now: func() time.Time { return at }}
	return tr.newPackageNames(cache, cfg)
}

var defNew = config.New{WindowDays: 7, SinceLastVisit: true}

func TestNewFirstRunUsesHomebrewDiff(t *testing.T) {
	cache, state := t.TempDir(), filepath.Join(t.TempDir(), "s.json")
	writeFile(t, filepath.Join(cache, "api/formula_names.before.txt"), "a\nb\n")
	writeFile(t, filepath.Join(cache, "api/formula_names.txt"), "a\nb\nc\n")
	writeFile(t, filepath.Join(cache, "api/cask_names.txt"), "x\ny\n") // no .before
	f, c := run(t, state, cache, time.Now(), defNew)
	if want := map[string]bool{"c": true}; !reflect.DeepEqual(f, want) {
		t.Errorf("formulae = %v, want %v", f, want)
	}
	if len(c) != 0 {
		t.Errorf("casks = %v, want none on a first run without a baseline", c)
	}
}

func TestNewSurvivesForeignBrewUpdates(t *testing.T) {
	cache, state := t.TempDir(), filepath.Join(t.TempDir(), "s.json")
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	names := filepath.Join(cache, "api/formula_names.txt")
	before := filepath.Join(cache, "api/formula_names.before.txt")
	writeFile(t, names, "a\n")
	run(t, state, cache, t0, defNew)

	// Another app updates twice; the .before baseline no longer shows "b".
	writeFile(t, before, "a\nb\n")
	writeFile(t, names, "a\nb\n")
	f, _ := run(t, state, cache, t0.Add(2*24*time.Hour), defNew)
	if !f["b"] {
		t.Fatalf("b should be new: %v", f)
	}
	// Five days later: still inside the 7 day window.
	if f, _ := run(t, state, cache, t0.Add(7*24*time.Hour), defNew); !f["b"] {
		t.Errorf("b should still be new: %v", f)
	}
	// Two days after that: past the window and the last visit was recent.
	if f, _ := run(t, state, cache, t0.Add(9*24*time.Hour+time.Hour), defNew); f["b"] {
		t.Errorf("b should no longer be new: %v", f)
	}
}

func TestNewSinceLastVisitAfterLongAbsence(t *testing.T) {
	cache, state := t.TempDir(), filepath.Join(t.TempDir(), "s.json")
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	names := filepath.Join(cache, "api/formula_names.txt")
	writeFile(t, names, "a\n")
	run(t, state, cache, t0, defNew)

	// "b" was seen at a visit; a month later it is not new any more.
	writeFile(t, names, "a\nb\n")
	run(t, state, cache, t0.Add(time.Hour), defNew)

	// Away for a month; meanwhile other tools pick up "c". The next start
	// sees it, and it stays new for the whole run, even after the window,
	// because the cutoff is the previous visit.
	writeFile(t, names, "a\nb\nc\n")
	tr := &newTracker{path: state, now: func() time.Time { return t0.Add(30 * 24 * time.Hour) }}
	f, _ := tr.newPackageNames(cache, defNew)
	if !f["c"] || f["b"] {
		t.Errorf("want c new and b not: %v", f)
	}
	tr.now = func() time.Time { return t0.Add(40 * 24 * time.Hour) }
	if f, _ := tr.newPackageNames(cache, defNew); !f["c"] {
		t.Errorf("c should stay new for the run: %v", f)
	}
	if f, _ := tr.newPackageNames(cache, config.New{WindowDays: 7}); f["c"] {
		t.Errorf("without since_last_visit, c is past the window: %v", f)
	}

	// The next start: the last visit was day 30, c was first seen then, and
	// it is now day 45: outside both.
	if f, _ := run(t, state, cache, t0.Add(45*24*time.Hour), defNew); f["c"] {
		t.Errorf("c should no longer be new: %v", f)
	}
}

func TestNewWithoutCache(t *testing.T) {
	f, c := run(t, filepath.Join(t.TempDir(), "s.json"), "", time.Now(), defNew)
	if len(f) != 0 || len(c) != 0 {
		t.Errorf("no cache dir: got %v, %v", f, c)
	}
}

func TestSeenMarksArePrunedWhenNoLongerNew(t *testing.T) {
	cache, state := t.TempDir(), filepath.Join(t.TempDir(), "s.json")
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	names := filepath.Join(cache, "api/formula_names.txt")
	writeFile(t, names, "a\n")
	writeFile(t, filepath.Join(cache, "api/cask_names.txt"), "x\n")
	run(t, state, cache, t0, defNew)
	writeFile(t, names, "a\nb\n")
	if f, _ := run(t, state, cache, t0.Add(time.Hour), defNew); !f["b"] {
		t.Fatalf("b should be new: %v", f)
	}

	tr := &newTracker{path: state, now: time.Now}
	tr.markSeen([]models.Package{
		{Name: "b", Type: models.PackageTypeFormula, Version: "1.0"},
		{Name: "x", Type: models.PackageTypeCask, Version: "2.0"}, // not new
	})
	want := map[string]string{"formula:b": "1.0", "cask:x": "2.0"}
	if got := tr.seenVersions(); !reflect.DeepEqual(got, want) {
		t.Fatalf("seen = %v, want %v", got, want)
	}

	// Still within the window: b's mark stays, x's (never new) goes.
	run(t, state, cache, t0.Add(2*24*time.Hour), defNew)
	if got := tr.seenVersions(); !reflect.DeepEqual(got, map[string]string{"formula:b": "1.0"}) {
		t.Fatalf("seen after 2 days = %v", got)
	}

	// Out of the window, also past the last visit: b is no longer new.
	run(t, state, cache, t0.Add(9*24*time.Hour), defNew)
	if got := tr.seenVersions(); len(got) != 0 {
		t.Fatalf("seen after b left the New list = %v, want none", got)
	}
}

func TestSeenMarksKeptWithoutNameList(t *testing.T) {
	state := filepath.Join(t.TempDir(), "s.json")
	tr := &newTracker{path: state, now: time.Now}
	tr.markSeen([]models.Package{{Name: "b", Type: models.PackageTypeFormula, Version: "1"}})
	run(t, state, t.TempDir(), time.Now(), defNew) // cache without name lists
	if len(tr.seenVersions()) != 1 {
		t.Fatal("marks must survive a run that could not read the name lists")
	}
}

func TestCaughtUpReplacesCutoff(t *testing.T) {
	cache, state := t.TempDir(), filepath.Join(t.TempDir(), "s.json")
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	names := filepath.Join(cache, "api/formula_names.txt")
	writeFile(t, names, "a\n")
	run(t, state, cache, t0, defNew)
	writeFile(t, names, "a\nb\n")
	run(t, state, cache, t0.Add(time.Hour), defNew) // b first seen

	tr := &newTracker{path: state, now: func() time.Time { return t0.Add(2 * time.Hour) }}
	tr.setCaughtUp(true)
	if got := tr.caughtUp(); !got.Equal(t0.Add(2 * time.Hour)) {
		t.Fatalf("caughtUp = %v", got)
	}

	writeFile(t, names, "a\nb\nc\n")
	f, _ := run(t, state, cache, t0.Add(3*time.Hour), defNew) // c first seen
	if want := map[string]bool{"c": true}; !reflect.DeepEqual(f, want) {
		t.Errorf("after caught up: %v, want %v", f, want)
	}
	// The mark also reaches back past the window, like since_last_visit.
	if f, _ := run(t, state, cache, t0.Add(30*24*time.Hour), defNew); !f["c"] {
		t.Errorf("c should be new until the next catch-up: %v", f)
	}

	tr.setCaughtUp(false)
	if !tr.caughtUp().IsZero() {
		t.Fatal("mark should be cleared")
	}
	f, _ = run(t, state, cache, t0.Add(3*time.Hour), defNew)
	if !f["b"] || !f["c"] {
		t.Errorf("after clearing, the window applies again: %v", f)
	}
}
