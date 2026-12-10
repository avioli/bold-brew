package services

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"bbrew/internal/models"
)

// DiskUsageService measures the disk space of installed packages and of the
// Homebrew download cache by walking the file system. It never needs root:
// whatever cannot be read is counted in Unreadable and left out of the sizes.
type DiskUsageService struct {
	mu      sync.RWMutex
	usage   map[string]*models.DiskUsage // by usageKey
	totals  models.DiskTotals
	scanned bool
	gen     int // bumped by every Scan; older scans drop their results
	homeDir string

	fullDiskAccess func() bool // overrides the check, for tests
	fdaOnce        sync.Once
	fda            bool
	getDirs        func() brewDirs
	flatpaks       func() []models.FlatpakInstall // installed Flatpaks; nil skips them
	scanLock       sync.Mutex                     // one scan at a time
	partialLock    sync.Mutex                     // one ScanSome at a time

	// Set by ScanSome, so that a full scan that started earlier does not put
	// back older figures: when the last ScanSome ran, and the packages it
	// measured (by usageKey, with when).
	lastPartial time.Time
	partialAt   map[string]time.Time

	// racks remembers each formula's measured versions (its rack in the
	// Cellar), in memory only, filled by the first scan: an installed
	// version never changes, so while the rack's versions are the same
	// folders, later scans reuse the figures instead of walking them.
	racksMu sync.Mutex
	racks   map[string]rackMemo
}

// rackMemo is a formula's measured versions and what they were measured
// from: each version folder's name, inode and modification time, and the
// current version.
type rackMemo struct {
	sig        string
	installed  int64
	old        int64
	paths      []models.SizedPath
	unreadable int
}

func NewDiskUsageService() *DiskUsageService {
	home, _ := os.UserHomeDir()
	return &DiskUsageService{
		usage:    map[string]*models.DiskUsage{},
		homeDir:  home,
		getDirs:  getBrewDirs,
		flatpaks: listFlatpakInstalls,
	}
}

func usageKey(t models.PackageType, name string) string {
	return string(t) + ":" + name
}

// Get returns the measured usage of a package, or nil if it has none (yet).
func (s *DiskUsageService) Get(t models.PackageType, name string) *models.DiskUsage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.usage[usageKey(t, name)]
}

// Totals returns the totals of the last finished scan, and whether one has
// finished.
func (s *DiskUsageService) Totals() (models.DiskTotals, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.totals, s.scanned
}

// Scan measures the given packages (only installed formulae and casks take
// space; cache files are found for any package) and the whole cache. It
// blocks; run it in the background. It returns false if a newer scan
// replaced it.
//
// Results show up as they are measured: each installed package is visible
// to Get as soon as it is done (earlier results stay until replaced), and
// progress, if not nil, is called after each one. Totals change only when
// the whole scan has finished.
func (s *DiskUsageService) Scan(pkgs []models.Package, progress func()) bool {
	s.mu.Lock()
	s.gen++
	gen := s.gen
	s.mu.Unlock()

	s.scanLock.Lock()
	defer s.scanLock.Unlock()
	if s.stale(gen) {
		return false
	}

	started := time.Now()
	dirs := s.getDirs()
	usage := map[string]*models.DiskUsage{}
	get := func(t models.PackageType, name string) *models.DiskUsage {
		k := usageKey(t, name)
		if usage[k] == nil {
			usage[k] = &models.DiskUsage{}
		}
		return usage[k]
	}
	var totals models.DiskTotals

	// Cache first (it only stats a few hundred files), so each package is
	// complete when it is published below and never changes afterwards.
	// A separate sizer, because downloads are reached through several
	// symlinks and each must count once.
	if dirs.Cache != "" {
		cz := newSizer()
		attributed := s.measureCache(cz, dirs.Cache, get)
		totals.Cache = newSizer().size(dirs.Cache)
		totals.CacheOther = max(totals.Cache-attributed, 0)
		totals.Unreadable += cz.unreadable
	}

	// Packages that are not installed only have downloads, which are
	// measured now: show them without waiting for the installed ones.
	installed := map[string]bool{}
	for i := range pkgs {
		if pkgs[i].LocallyInstalled {
			installed[usageKey(pkgs[i].Type, pkgs[i].Name)] = true
		}
	}
	for k, u := range usage {
		if !installed[k] && !s.publishFull(gen, started, k, u) {
			return false
		}
	}

	// Installed files. One sizer for all of them, so a file hard linked
	// into two places counts once.
	z := newSizer()
	for i := range pkgs {
		if s.stale(gen) {
			return false
		}
		p := &pkgs[i]
		if !p.LocallyInstalled {
			continue
		}
		var u *models.DiskUsage
		switch {
		case p.Type == models.PackageTypeFormula && p.Formula != nil:
			u = get(p.Type, p.Name)
			s.measureFormula(z, dirs, p.Formula, u)
			totals.Formulae += u.Installed
			totals.Old += u.Old
		case p.Type == models.PackageTypeCask && p.Cask != nil:
			u = get(p.Type, p.Name)
			s.measureCask(z, dirs, p.Cask, u)
			totals.Casks += u.Installed
			totals.AppData += u.AppData
		default:
			continue
		}
		if !s.publishFull(gen, started, usageKey(p.Type, p.Name), u) {
			return false
		}
		if progress != nil {
			progress()
		}
	}
	if !s.measureFlatpaks(gen, z, get, &totals, progress) {
		return false
	}
	totals.Unreadable += z.unreadable

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != gen {
		return false
	}
	// A ScanSome since this scan started measured some things later: keep
	// its figures (its downloads for every package, and the packages it
	// measured).
	if s.lastPartial.After(started) {
		for k, u := range usage {
			if cur := s.usage[k]; cur != nil {
				u.Cache, u.CachePaths = cur.Cache, cur.CachePaths
			} else {
				u.Cache, u.CachePaths = 0, nil
			}
		}
		for k, at := range s.partialAt {
			if at.After(started) && s.usage[k] != nil {
				usage[k] = s.usage[k]
			}
		}
		totals.Cache, totals.CacheOther = s.totals.Cache, s.totals.CacheOther
	}
	// The complete map also drops packages that are gone since the last scan.
	s.usage, s.totals, s.scanned = usage, totals, true
	return true
}

// publishFull is publish for a full scan that started at started: it keeps
// what a later ScanSome measured.
func (s *DiskUsageService) publishFull(gen int, started time.Time, key string, u *models.DiskUsage) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != gen {
		return false
	}
	if s.partialAt[key].After(started) {
		return true
	}
	s.usage[key] = u
	return true
}

// ScanSome measures the download cache again and the given packages' files,
// and updates their figures and the totals: after an action changed a few
// packages (fetch, cleanup, install...), instead of a full Scan. Other
// packages keep their installed figures. It blocks; it is quick, as it only
// walks the cache and pkgs.
func (s *DiskUsageService) ScanSome(pkgs []models.Package) {
	s.partialLock.Lock()
	defer s.partialLock.Unlock()
	dirs := s.getDirs()

	cacheUsage := map[string]*models.DiskUsage{}
	getCache := func(t models.PackageType, name string) *models.DiskUsage {
		k := usageKey(t, name)
		if cacheUsage[k] == nil {
			cacheUsage[k] = &models.DiskUsage{}
		}
		return cacheUsage[k]
	}
	var cacheTotal, cacheOther int64
	if dirs.Cache != "" {
		attributed := s.measureCache(newSizer(), dirs.Cache, getCache)
		cacheTotal = newSizer().size(dirs.Cache)
		cacheOther = max(cacheTotal-attributed, 0)
	}

	measured := map[string]*models.DiskUsage{}
	z := newSizer()
	for i := range pkgs {
		p := &pkgs[i]
		u := &models.DiskUsage{}
		switch {
		case !p.LocallyInstalled:
		case p.Type == models.PackageTypeFormula && p.Formula != nil:
			s.measureFormula(z, dirs, p.Formula, u)
		case p.Type == models.PackageTypeCask && p.Cask != nil:
			s.measureCask(z, dirs, p.Cask, u)
		default:
			continue // Flatpaks and App Store apps: no files of ours to walk
		}
		measured[usageKey(p.Type, p.Name)] = u
	}

	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.partialAt == nil {
		s.partialAt = map[string]time.Time{}
	}
	next := make(map[string]*models.DiskUsage, len(s.usage)+len(cacheUsage))
	for k, u := range s.usage {
		cp := *u // readers may hold the old one
		cp.Cache, cp.CachePaths = 0, nil
		next[k] = &cp
	}
	for k, u := range measured {
		old := next[k]
		if old == nil {
			old = &models.DiskUsage{}
		}
		if strings.HasPrefix(k, string(models.PackageTypeCask)+":") {
			s.totals.Casks += u.Installed - old.Installed
			s.totals.AppData += u.AppData - old.AppData
		} else {
			s.totals.Formulae += u.Installed - old.Installed
			s.totals.Old += u.Old - old.Old
		}
		next[k] = u
		s.partialAt[k] = now
	}
	for k, c := range cacheUsage {
		u := next[k]
		if u == nil {
			u = &models.DiskUsage{}
			next[k] = u
		}
		u.Cache, u.CachePaths = c.Cache, c.CachePaths
	}
	for k, u := range next {
		if u.Installed == 0 && u.Cache == 0 && u.AppData == 0 && len(u.InstalledPaths) == 0 && u.Runtime == "" {
			delete(next, k) // nothing left, e.g. downloads cleaned up
		}
	}
	s.usage = next
	s.totals.Cache, s.totals.CacheOther = cacheTotal, cacheOther
	s.lastPartial = now
}

// measureFlatpaks records every installed Flatpak app (installed or listed
// or not): the size flatpak reports, its data in ~/.var/app and the
// runtime it uses. Runtimes count once in the totals. It returns false if a
// newer scan started.
func (s *DiskUsageService) measureFlatpaks(gen int, z *sizer, get func(models.PackageType, string) *models.DiskUsage,
	totals *models.DiskTotals, progress func()) bool {
	if s.flatpaks == nil {
		return true
	}
	installs := s.flatpaks()
	runtimes := map[string]int64{} // by "id/branch"
	for _, in := range installs {
		if !in.IsApp {
			runtimes[in.ID+"/"+in.Branch] += in.Size
			totals.FlatpakRuntimes += in.Size
		}
	}
	for _, in := range installs {
		if !in.IsApp {
			continue
		}
		if s.stale(gen) {
			return false
		}
		u := get(models.PackageTypeFlatpak, in.ID)
		u.Installed += in.Size
		u.InstalledPaths = append(u.InstalledPaths, models.SizedPath{Path: in.ID, Bytes: in.Size, Label: in.Branch})
		if s.homeDir != "" {
			data := filepath.Join(s.homeDir, ".var", "app", in.ID)
			if paths, n := z.sizePaths([]string{data}); n > 0 {
				u.AppDataPaths, u.AppData = paths, n
			}
		}
		if id, branch := runtimeID(in.Runtime); id != "" {
			u.Runtime, u.RuntimeSize = in.Runtime, runtimes[id+"/"+branch]
		}
		totals.Flatpak += in.Size
		totals.FlatpakData += u.AppData
		if !s.publish(gen, usageKey(models.PackageTypeFlatpak, in.ID), u) {
			return false
		}
		if progress != nil {
			progress()
		}
	}
	return true
}

// publish makes one finished package visible to Get, unless a newer scan
// started.
func (s *DiskUsageService) publish(gen int, key string, u *models.DiskUsage) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != gen {
		return false
	}
	s.usage[key] = u // s.usage is only touched under s.mu
	return true
}

func (s *DiskUsageService) stale(gen int) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.gen != gen
}

// measureFormula sizes every installed version (keg) in the Cellar. The
// linked keg, or the newest installed one, is current; the rest are old,
// which `brew cleanup` would remove.
func (s *DiskUsageService) measureFormula(z *sizer, dirs brewDirs, f *models.Formula, u *models.DiskUsage) {
	if dirs.Cellar == "" {
		return
	}
	before := z.unreadable
	rack := filepath.Join(dirs.Cellar, f.Name)
	entries, err := os.ReadDir(rack)
	if err != nil {
		if !os.IsNotExist(err) {
			u.Unreadable++
		}
		return
	}
	current := f.LinkedKeg
	if current == "" && len(f.Installed) > 0 {
		current = f.Installed[len(f.Installed)-1].Version
	}
	sig := rackSignature(rack, entries, current)
	s.racksMu.Lock()
	memo, ok := s.racks[rack]
	s.racksMu.Unlock()
	if ok && sig != "" && memo.sig == sig {
		u.Installed += memo.installed
		u.Old += memo.old
		u.InstalledPaths = append(u.InstalledPaths, memo.paths...)
		u.Unreadable += memo.unreadable
		return
	}
	startInstalled, startOld, startPaths := u.Installed, u.Old, len(u.InstalledPaths)
	defer func() {
		if sig == "" {
			return
		}
		s.racksMu.Lock()
		defer s.racksMu.Unlock()
		if s.racks == nil {
			s.racks = map[string]rackMemo{}
		}
		s.racks[rack] = rackMemo{
			sig: sig, installed: u.Installed - startInstalled, old: u.Old - startOld,
			paths:      append([]models.SizedPath(nil), u.InstalledPaths[startPaths:]...),
			unreadable: z.unreadable - before,
		}
	}()
	// Measure the current keg first, so files hard linked between versions
	// count towards it rather than towards an old one.
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].Name() == current && entries[j].Name() != current
	})
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		n := z.size(filepath.Join(rack, e.Name()))
		label := "old"
		if e.Name() == current || len(entries) == 1 {
			label = "current"
		} else {
			u.Old += n
		}
		u.Installed += n
		u.InstalledPaths = append(u.InstalledPaths, models.SizedPath{
			Path: filepath.Join(rack, e.Name()), Bytes: n, Label: label,
		})
	}
	u.Unreadable += z.unreadable - before
}

// caskInstallArtifacts are the cask artifact kinds whose "target" is a path
// the cask installed (binaries, completions and manpages are symlinks into
// the app or the Caskroom and are not counted).
var caskInstallArtifacts = map[string]bool{
	"app": true, "suite": true, "artifact": true, "font": true, "prefpane": true,
	"qlplugin": true, "mdimporter": true, "colorpicker": true, "dictionary": true,
	"service": true, "audio_unit_plugin": true, "vst_plugin": true, "vst3_plugin": true,
	"screen_saver": true, "input_method": true, "internet_plugin": true, "keyboard_layout": true,
}

// measureCask sizes the Caskroom entry, the installed artifacts, the paths
// the uninstall stanza deletes (where .pkg installed casks put their files)
// and, as app data, the paths the zap stanza trashes.
func (s *DiskUsageService) measureCask(z *sizer, dirs brewDirs, c *models.Cask, u *models.DiskUsage) {
	var installed, appData []string
	if dirs.Caskroom != "" {
		installed = append(installed, filepath.Join(dirs.Caskroom, c.Token))
	}
	for _, a := range c.Artifacts {
		for kind, v := range a {
			switch {
			case caskInstallArtifacts[kind]:
				if t, ok := a["target"].(string); ok {
					installed = append(installed, t) // literal: font names may contain [ ]
				}
			case kind == "pkg":
				u.PkgFiles = true
			case kind == "uninstall":
				installed = append(installed, s.stanzaPaths(v, u)...)
			case kind == "zap":
				appData = append(appData, s.stanzaPaths(v, u)...)
			}
		}
	}

	before := z.unreadable
	u.InstalledPaths, u.Installed = z.sizePaths(installed)
	u.AppDataPaths, u.AppData = z.sizePaths(appData)
	u.Unreadable += z.unreadable - before
}

// stanzaPaths returns the delete and trash paths of an uninstall or zap
// stanza ([{"delete": ..., "trash": [...]}]), with ~ and globs expanded.
// Privacy-protected locations are recorded in u.Skipped instead.
func (s *DiskUsageService) stanzaPaths(v any, u *models.DiskUsage) []string {
	var out []string
	list, _ := v.([]any)
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		for _, key := range []string{"delete", "trash"} {
			for _, p := range anyStrings(m[key]) {
				p = s.expandHome(p)
				if !filepath.IsAbs(p) {
					continue
				}
				if s.protected(p) {
					u.Skipped = append(u.Skipped, p)
					continue
				}
				if strings.ContainsAny(p, "*?") {
					matches, _ := filepath.Glob(p)
					out = append(out, matches...)
				} else {
					out = append(out, p)
				}
			}
		}
	}
	return out
}

// anyStrings converts a JSON string or list of strings.
func anyStrings(v any) []string {
	switch t := v.(type) {
	case string:
		return []string{t}
	case []any:
		var out []string
		for _, e := range t {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func (s *DiskUsageService) expandHome(p string) string {
	if s.homeDir != "" && (p == "~" || strings.HasPrefix(p, "~/")) {
		return filepath.Join(s.homeDir, p[1:])
	}
	return p
}

// appDataDirs (under the home directory) hold other apps' data. Since
// macOS 14, reading them asks "would like to access data from other apps"
// even with Full Disk Access, so they are never read.
var appDataDirs = []string{"Library/Containers", "Library/Group Containers"}

// privacyDirs (under the home directory) need Full Disk Access or a
// per-folder grant: without one, reading them prompts (Desktop, Documents,
// ...) or fails. They are read only with Full Disk Access.
var privacyDirs = []string{
	"Desktop", "Documents", "Downloads", "Pictures", "Movies", "Music",
	"Library/Mobile Documents", "Library/Mail", "Library/Messages", "Library/Safari",
	"Library/Calendars", "Library/Reminders", "Library/HomeKit", "Library/Photos",
	"Library/Application Support/AddressBook", "Library/Application Support/CallHistoryDB",
	"Library/Application Support/com.apple.TCC",
}

// protected reports whether reading p could make macOS ask for permission.
func (s *DiskUsageService) protected(p string) bool {
	if s.homeDir == "" {
		return false
	}
	rel, err := filepath.Rel(s.homeDir, p)
	if err != nil || strings.HasPrefix(rel, "..") {
		return false
	}
	under := func(dirs []string) bool {
		for _, d := range dirs {
			if rel == d || strings.HasPrefix(rel, d+string(filepath.Separator)) {
				return true
			}
		}
		return false
	}
	if under(appDataDirs) {
		return true
	}
	return under(privacyDirs) && !s.hasFullDiskAccess()
}

// hasFullDiskAccess reports whether this process (that is, the terminal
// running it) has Full Disk Access, checked once. Opening the user TCC
// database needs it, and failing to open it never prompts.
func (s *DiskUsageService) hasFullDiskAccess() bool {
	s.fdaOnce.Do(func() {
		if s.fullDiskAccess != nil {
			s.fda = s.fullDiskAccess()
			return
		}
		f, err := os.Open(filepath.Join(s.homeDir, "Library/Application Support/com.apple.TCC/TCC.db")) // #nosec G304 - fixed path
		if err == nil {
			_ = f.Close()
			s.fda = true
		}
	})
	return s.fda
}

// measureCache attributes the files in the Homebrew cache to packages by
// name. Formula downloads are $CACHE/<name>--<version> (and
// <name>_bottle_manifest--<version>), cask downloads $CACHE/Cask/<token>--<version>.ext;
// most are symlinks into $CACHE/downloads. It returns the attributed total.
func (s *DiskUsageService) measureCache(z *sizer, cache string, get func(models.PackageType, string) *models.DiskUsage) int64 {
	var total int64
	scan := func(dir string, t models.PackageType) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			name, _, ok := strings.Cut(e.Name(), "--")
			if !ok || name == "" {
				continue
			}
			name = strings.TrimSuffix(name, "_bottle_manifest")
			path := filepath.Join(dir, e.Name())
			target, err := filepath.EvalSymlinks(path)
			if err != nil {
				continue // dangling link
			}
			n := z.size(target)
			if n == 0 {
				continue
			}
			u := get(t, name)
			u.Cache += n
			u.CachePaths = append(u.CachePaths, models.SizedPath{Path: path, Bytes: n})
			total += n
		}
	}
	scan(cache, models.PackageTypeFormula)
	scan(filepath.Join(cache, "Cask"), models.PackageTypeCask)
	return total
}

// rackSignature identifies a rack's version folders as they are now: name,
// inode and modification time of each, and the current version. "" when
// one cannot be read (then nothing is remembered).
func rackSignature(rack string, entries []os.DirEntry, current string) string {
	var sb strings.Builder
	sb.WriteString(current)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		info, err := os.Lstat(filepath.Join(rack, e.Name()))
		if err != nil {
			return ""
		}
		var ino uint64
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			ino = st.Ino
		}
		fmt.Fprintf(&sb, "|%s:%d:%d", e.Name(), ino, info.ModTime().UnixNano())
	}
	return sb.String()
}

// sizer adds up allocated sizes like du: symlinks are not followed and a
// file with several hard links counts once per sizer.
type sizer struct {
	seen       map[[2]uint64]bool
	unreadable int
}

func newSizer() *sizer {
	return &sizer{seen: map[[2]uint64]bool{}}
}

// size returns the allocated size of root and everything below it.
func (z *sizer) size(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			if !os.IsNotExist(err) {
				z.unreadable++
			}
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			if !os.IsNotExist(err) {
				z.unreadable++
			}
			return nil
		}
		total += z.allocated(info)
		return nil
	})
	return total
}

func (z *sizer) allocated(info fs.FileInfo) int64 {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return info.Size()
	}
	if !info.IsDir() && st.Nlink > 1 {
		key := [2]uint64{uint64(st.Dev), st.Ino} // #nosec G115 - device ids are never negative
		if z.seen[key] {
			return 0
		}
		z.seen[key] = true
	}
	return st.Blocks * 512
}

// sizePaths measures paths that exist, skipping duplicates and paths inside
// another measured path, largest first.
func (z *sizer) sizePaths(paths []string) ([]models.SizedPath, int64) {
	clean := make([]string, 0, len(paths))
	for _, p := range paths {
		clean = append(clean, filepath.Clean(p))
	}
	sort.Strings(clean)

	var out []models.SizedPath
	var total int64
	last := ""
	for _, p := range clean {
		if last != "" && (p == last || strings.HasPrefix(p, last+string(filepath.Separator))) {
			continue
		}
		if _, err := os.Lstat(p); err != nil {
			if !os.IsNotExist(err) {
				z.unreadable++
			}
			continue
		}
		last = p
		n := z.size(p)
		out = append(out, models.SizedPath{Path: p, Bytes: n})
		total += n
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Bytes > out[j].Bytes })
	return out, total
}
