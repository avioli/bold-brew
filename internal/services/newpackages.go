package services

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"bbrew/internal/config"
	"bbrew/internal/models"
)

// New packages
//
// Homebrew's own record of what is new is one update deep: when installing
// from the API (the default), `brew update` moves {formula,cask}_names.txt in
// $(brew --cache)/api to *_names.before.txt before fetching new data, and
// update-report diffs the two files. Anything else that runs `brew update`
// (another app checking hourly, a cron job) rotates that baseline, so the diff
// is usually empty by the time bbrew starts.
//
// So bbrew keeps its own record, new-packages.json in the config directory:
// the time it first saw each name, and when bbrew was last started. A package
// is new when it was first seen after the cutoff: now minus the window, or the
// previous visit when that is earlier (and enabled), so a long absence still
// shows everything that arrived meanwhile.

// newState is the saved record.
type newState struct {
	LastVisit int64            `json:"last_visit"` // unix seconds, 0 = never
	Formulae  map[string]int64 `json:"formulae"`   // name -> first seen, 0 = baseline
	Casks     map[string]int64 `json:"casks"`
	// Seen: new packages whose page was opened (gh, gs, gf), keyed by
	// seenKey, with the version then current. A newer version is new again.
	// Marks are dropped once the package is no longer new.
	Seen map[string]string `json:"seen,omitempty"`
	// CaughtUp, when set (unix seconds), replaces the cutoff: only packages
	// first seen after it are new. Set and cleared by aw and aW.
	CaughtUp int64 `json:"caught_up,omitempty"`
}

// seenKey identifies a package in newState.Seen.
func seenKey(p *models.Package) string {
	return string(p.Type) + ":" + p.Name
}

// newTracker computes New flags and keeps the record up to date.
type newTracker struct {
	mu        sync.Mutex
	path      string // empty: new-packages.json in config.Dir()
	once      sync.Once
	prevVisit time.Time // the visit before this run; zero if none
	// caught caches the caught-up mark once read (caughtKnown).
	caught      time.Time
	caughtKnown bool
	now         func() time.Time
}

var defaultNewTracker = &newTracker{now: time.Now}

func (t *newTracker) file() string {
	if t.path == "" {
		return filepath.Join(config.Dir(), "new-packages.json")
	}
	return t.path
}

func (t *newTracker) load() newState {
	var s newState
	if data, err := os.ReadFile(t.file()); err == nil { // #nosec G304 - bbrew's own file
		_ = json.Unmarshal(data, &s)
	}
	return s
}

func (t *newTracker) save(s newState) {
	data, err := json.Marshal(s)
	if err != nil {
		return
	}
	path := t.file()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

// newPackageNames returns the formulae and casks that are new, by the rules
// above, and records any names seen for the first time.
func (t *newTracker) newPackageNames(cacheDir string, cfg config.New) (formulae, casks map[string]bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	s := t.load()

	// The first call of the run takes the previous visit and records this one.
	t.once.Do(func() {
		if s.LastVisit > 0 {
			t.prevVisit = time.Unix(s.LastVisit, 0)
		}
		s.LastVisit = now.Unix()
	})

	cutoff := now.Add(-cfg.Window())
	if cfg.SinceLastVisit && !t.prevVisit.IsZero() && t.prevVisit.Before(cutoff) {
		cutoff = t.prevVisit
	}
	t.cacheCaughtUp(s)
	if !t.caught.IsZero() {
		cutoff = t.caught
	}

	if cacheDir == "" {
		t.save(s)
		return map[string]bool{}, map[string]bool{}
	}
	api := filepath.Join(cacheDir, "api")
	tracked := map[string]bool{} // kinds whose name list could be read
	track := func(kind string, seen map[string]int64) (map[string]int64, map[string]bool) {
		current := readNameSet(filepath.Join(api, kind+"_names.txt"))
		if current == nil { // no list to compare: keep the record as it is
			return seen, map[string]bool{}
		}
		tracked[kind] = true
		before := readNameSet(filepath.Join(api, kind+"_names.before.txt"))
		firstRun := seen == nil
		next := make(map[string]int64, len(current))
		added := map[string]bool{}
		for name := range current {
			at, ok := seen[name]
			if !ok {
				// A new name, unless this is the first run, when only what
				// Homebrew itself reports as new counts.
				if !firstRun || (before != nil && !before[name]) {
					at = now.Unix()
				}
			}
			next[name] = at // names gone from the list are dropped
			if at > 0 && time.Unix(at, 0).After(cutoff) {
				added[name] = true
			}
		}
		return next, added
	}
	s.Formulae, formulae = track("formula", s.Formulae)
	s.Casks, casks = track("cask", s.Casks)

	// Forget seen marks of packages that are no longer new.
	for key := range s.Seen {
		kind, name, _ := strings.Cut(key, ":")
		added := formulae
		if kind == string(models.PackageTypeCask) {
			added = casks
		}
		if tracked[kind] && !added[name] {
			delete(s.Seen, key)
		}
	}
	t.save(s)
	return formulae, casks
}

// seenVersions returns the seen marks: seenKey -> version.
func (t *newTracker) seenVersions() map[string]string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.load().Seen
}

// markSeen records pkgs as seen at their current version.
func (t *newTracker) markSeen(pkgs []models.Package) {
	if len(pkgs) == 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.load()
	if s.Seen == nil {
		s.Seen = map[string]string{}
	}
	for i := range pkgs {
		s.Seen[seenKey(&pkgs[i])] = pkgs[i].Version
	}
	t.save(s)
}

// caughtUp returns the caught-up mark, or the zero time when none is set.
func (t *newTracker) caughtUp() time.Time {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.caughtKnown {
		t.cacheCaughtUp(t.load())
	}
	return t.caught
}

// cacheCaughtUp keeps the mark from s in memory. The caller holds t.mu.
func (t *newTracker) cacheCaughtUp(s newState) {
	t.caught, t.caughtKnown = time.Time{}, true
	if s.CaughtUp > 0 {
		t.caught = time.Unix(s.CaughtUp, 0)
	}
}

// setCaughtUp sets the caught-up mark to now when on, or clears it.
func (t *newTracker) setCaughtUp(on bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.load()
	s.CaughtUp = 0
	if on {
		s.CaughtUp = t.now().Unix()
	}
	t.cacheCaughtUp(s)
	t.save(s)
}

// readNameSet reads one name per line, or returns nil if the file cannot be read.
func readNameSet(path string) map[string]bool {
	f, err := os.Open(path) // #nosec G304 - path is inside the Homebrew cache
	if err != nil {
		return nil
	}
	defer f.Close()
	names := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if name := strings.TrimSpace(sc.Text()); name != "" {
			names[name] = true
		}
	}
	return names
}
