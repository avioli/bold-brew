package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bbrew/internal/models"
)

func TestDiskUsageScan(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	dirs := brewDirs{
		Cache:    filepath.Join(root, "cache"),
		Cellar:   filepath.Join(root, "Cellar"),
		Caskroom: filepath.Join(root, "Caskroom"),
	}
	big := strings.Repeat("x", 64*1024)

	// Formula with a current and an old keg; the old one hard links a file
	// from the current one, which must count once.
	writeFile(t, filepath.Join(dirs.Cellar, "foo/2.0/bin/foo"), big)
	writeFile(t, filepath.Join(dirs.Cellar, "foo/1.0/bin/foo-old"), big)
	if err := os.Link(filepath.Join(dirs.Cellar, "foo/2.0/bin/foo"), filepath.Join(dirs.Cellar, "foo/1.0/bin/foo-link")); err != nil {
		t.Fatal(err)
	}

	// Cache: a formula bottle and manifest, a cask download, all symlinks
	// into downloads/, plus an orphan download.
	writeFile(t, filepath.Join(dirs.Cache, "downloads/aaa--foo--2.0.bottle.tar.gz"), big)
	writeFile(t, filepath.Join(dirs.Cache, "downloads/bbb--foo-2.0.bottle_manifest.json"), "{}")
	writeFile(t, filepath.Join(dirs.Cache, "downloads/ccc--bar.dmg"), big)
	writeFile(t, filepath.Join(dirs.Cache, "downloads/orphan"), big)
	link := func(target, name string) {
		if err := os.Symlink(target, filepath.Join(dirs.Cache, name)); err != nil {
			t.Fatal(err)
		}
	}
	link("downloads/aaa--foo--2.0.bottle.tar.gz", "foo--2.0")
	link("downloads/bbb--foo-2.0.bottle_manifest.json", "foo_bottle_manifest--2.0")
	if err := os.MkdirAll(filepath.Join(dirs.Cache, "Cask"), 0o755); err != nil {
		t.Fatal(err)
	}
	link("../downloads/ccc--bar.dmg", "Cask/bar--1.0.dmg")

	// Cask with an app (a name with glob characters), zap data and a
	// zap path inside a privacy-protected directory.
	app := filepath.Join(home, "Applications/Bar [x].app")
	writeFile(t, filepath.Join(app, "Contents/MacOS/bar"), big)
	writeFile(t, filepath.Join(dirs.Caskroom, "bar/1.0/.metadata"), "m")
	writeFile(t, filepath.Join(home, "Library/Caches/com.bar/data"), big)
	writeFile(t, filepath.Join(home, "Library/Containers/com.bar/data"), big)

	pkgs := []models.Package{
		{Name: "foo", Type: models.PackageTypeFormula, LocallyInstalled: true,
			Formula: &models.Formula{Name: "foo", LinkedKeg: "2.0"}},
		{Name: "bar", Type: models.PackageTypeCask, LocallyInstalled: true,
			Cask: &models.Cask{Token: "bar", Artifacts: []map[string]any{
				{"app": []any{"Bar [x].app"}, "target": app},
				{"binary": []any{"bar"}, "target": "/nonexistent/bin/bar"},
				{"zap": []any{map[string]any{"trash": []any{
					"~/Library/Caches/com.ba*",
					"~/Library/Containers/com.bar",
					"~/Library/Preferences/missing.plist",
				}}}},
			}}},
	}

	s := NewDiskUsageService()
	s.homeDir = home
	s.fullDiskAccess = func() bool { return false }
	s.getDirs = func() brewDirs { return dirs }
	// Flatpak: an app with data in ~/.var/app, its runtime and another one.
	writeFile(t, filepath.Join(home, ".var/app/org.example.Calc/config/x"), big)
	s.flatpaks = func() []models.FlatpakInstall {
		return []models.FlatpakInstall{
			{ID: "org.example.Calc", Branch: "stable", Version: "1.0", Size: 5_200_000,
				Runtime: "org.example.Platform/aarch64/51", IsApp: true},
			{ID: "org.example.Platform", Branch: "51", Size: 1_200_000_000},
			{ID: "org.example.GL", Branch: "26", Size: 400_000_000},
		}
	}
	progress := 0
	if !s.Scan(pkgs, func() { progress++ }) {
		t.Fatal("scan reported stale")
	}

	if progress != 3 { // foo, bar and the flatpak
		t.Errorf("progress called %d times, want once per installed package", progress)
	}

	foo := s.Get(models.PackageTypeFormula, "foo")
	if foo == nil || len(foo.InstalledPaths) != 2 {
		t.Fatalf("foo usage = %+v", foo)
	}
	if foo.Old <= 0 || foo.Old >= foo.Installed {
		t.Errorf("foo old = %d of %d, want part of it", foo.Old, foo.Installed)
	}
	// Two distinct 64K files (the hard link counts once) plus directories.
	if foo.Installed < 2*64*1024 || foo.Installed >= 3*64*1024 {
		t.Errorf("foo installed = %d, hard link counted twice?", foo.Installed)
	}
	if len(foo.CachePaths) != 2 || foo.Cache < 64*1024 {
		t.Errorf("foo cache = %d %+v", foo.Cache, foo.CachePaths)
	}

	bar := s.Get(models.PackageTypeCask, "bar")
	if bar == nil {
		t.Fatal("no usage for bar")
		return // t.Fatal stops the test; staticcheck does not know that here
	}
	if len(bar.InstalledPaths) != 2 || bar.Installed < 64*1024 {
		t.Errorf("bar installed = %d %+v", bar.Installed, bar.InstalledPaths)
	}
	calc := s.Get(models.PackageTypeFlatpak, "org.example.Calc")
	if calc == nil {
		t.Fatal("no usage for the flatpak")
		return
	}
	if calc.Installed != 5_200_000 || calc.AppData < 64*1024 ||
		calc.Runtime != "org.example.Platform/aarch64/51" || calc.RuntimeSize != 1_200_000_000 {
		t.Errorf("flatpak usage = %+v", *calc)
	}
	if tot, _ := s.Totals(); tot.Flatpak != 5_200_000 || tot.FlatpakRuntimes != 1_600_000_000 || tot.FlatpakData != calc.AppData {
		t.Errorf("flatpak totals = %+v", tot)
	}

	if bar.Cache < 64*1024 {
		t.Errorf("bar cache = %d", bar.Cache)
	}
	if len(bar.AppDataPaths) != 1 || !strings.HasSuffix(bar.AppDataPaths[0].Path, "com.bar") {
		t.Errorf("bar app data = %+v", bar.AppDataPaths)
	}
	if len(bar.Skipped) != 1 || !strings.Contains(bar.Skipped[0], "Containers") {
		t.Errorf("bar skipped = %v", bar.Skipped)
	}

	tot, ok := s.Totals()
	if !ok || tot.Formulae != foo.Installed || tot.Casks != bar.Installed || tot.AppData != bar.AppData {
		t.Errorf("totals = %+v", tot)
	}
	if tot.CacheOther < 64*1024 {
		t.Errorf("orphan download not in CacheOther: %+v", tot)
	}
}

func TestDiskUsageProtected(t *testing.T) {
	for _, fda := range []bool{false, true} {
		s := &DiskUsageService{homeDir: "/Users/me", fullDiskAccess: func() bool { return fda }}
		for p, want := range map[string]bool{
			"/Users/me/Documents/x":                 !fda,
			"/Users/me/Library/Safari/Extensions":   !fda,
			"/Users/me/Library/Containers":          true, // prompts even with Full Disk Access
			"/Users/me/Library/Group Containers/a":  true,
			"/Users/me/Library/Caches/x":            false,
			"/Users/me/DocumentsX":                  false,
			"/Library/Application Support/whatever": false,
		} {
			if got := s.protected(p); got != want {
				t.Errorf("fda=%v: protected(%q) = %v, want %v", fda, p, got, want)
			}
		}
	}
}

func TestParseFlatpakList(t *testing.T) {
	out := "org.gnome.Calculator\tstable\t51.1\t5.2\u00a0MB\torg.gnome.Platform/aarch64/51\n" +
		"org.gnome.Platform\t51\t\t1.2\u00a0GB\t\n\n"
	apps := parseFlatpakList(out, true, false)
	if len(apps) != 2 {
		t.Fatalf("got %d entries", len(apps))
	}
	a := apps[0]
	if a.ID != "org.gnome.Calculator" || a.Branch != "stable" || a.Version != "51.1" ||
		a.Size != 5_200_000 || a.Runtime != "org.gnome.Platform/aarch64/51" || !a.IsApp {
		t.Errorf("app = %+v", a)
	}
	if apps[1].Size != 1_200_000_000 {
		t.Errorf("runtime size = %d", apps[1].Size)
	}
	for text, want := range map[string]int64{
		"803 bytes": 803, "1 byte": 1, "12.5 kB": 12_500, "3 TB": 3_000_000_000_000, "": 0, "big": 0,
	} {
		if got := parseFlatpakSize(text); got != want {
			t.Errorf("parseFlatpakSize(%q) = %d, want %d", text, got, want)
		}
	}
	if id, branch := runtimeID("org.gnome.Platform/aarch64/51"); id != "org.gnome.Platform" || branch != "51" {
		t.Errorf("runtimeID = %s, %s", id, branch)
	}
}

func TestDiskTotalsMessage(t *testing.T) {
	const mb = 1024 * 1024
	tests := []struct {
		totals models.DiskTotals
		want   string
	}{
		{models.DiskTotals{}, "Disk: 0B used"},
		{models.DiskTotals{Formulae: 148 * mb, Cache: 41 * mb},
			"Disk: formulae 148M, cache 41M"},
		{models.DiskTotals{Formulae: 10 * mb, Old: 2 * mb, Casks: 5 * mb, Flatpak: 5 * mb, FlatpakRuntimes: 1024 * mb},
			"Disk: formulae 10M (2.0M old), casks 5.0M, flatpak 5.0M, flatpak runtimes 1.0G"},
		{models.DiskTotals{Unreadable: 2}, "Disk: 0B used (2 unreadable)"},
	}
	for _, tt := range tests {
		if got := diskTotalsMessage(tt.totals); got != tt.want {
			t.Errorf("got %q, want %q", got, tt.want)
		}
	}
}

func TestDiskUsageScanSome(t *testing.T) {
	root := t.TempDir()
	dirs := brewDirs{
		Cache:    filepath.Join(root, "cache"),
		Cellar:   filepath.Join(root, "Cellar"),
		Caskroom: filepath.Join(root, "Caskroom"),
	}
	big := strings.Repeat("x", 64*1024)
	writeFile(t, filepath.Join(dirs.Cellar, "foo/1.0/bin/foo"), big)
	writeFile(t, filepath.Join(dirs.Cellar, "baz/1.0/bin/baz"), big)
	_ = os.MkdirAll(filepath.Join(dirs.Cache, "Cask"), 0o755)

	formula := func(name string) models.Package {
		return models.Package{Name: name, Type: models.PackageTypeFormula, LocallyInstalled: true,
			Formula: &models.Formula{Name: name, LinkedKeg: "1.0"}}
	}
	s := NewDiskUsageService()
	s.homeDir = filepath.Join(root, "home")
	s.fullDiskAccess = func() bool { return false }
	s.getDirs = func() brewDirs { return dirs }
	s.flatpaks = nil
	foo, baz := formula("foo"), formula("baz")
	s.Scan([]models.Package{foo, baz}, nil)
	before, _ := s.Totals()

	// A cask is fetched and foo gets a second version; baz is untouched.
	writeFile(t, filepath.Join(dirs.Cache, "downloads/ccc--qux.dmg"), big)
	if err := os.Symlink("../downloads/ccc--qux.dmg", filepath.Join(dirs.Cache, "Cask/qux--2.0.dmg")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dirs.Cellar, "foo/2.0/bin/foo"), big)
	foo.Formula.LinkedKeg = "2.0"
	qux := models.Package{Name: "qux", Type: models.PackageTypeCask}
	bazBefore := s.Get(models.PackageTypeFormula, "baz")
	s.ScanSome([]models.Package{foo, qux})

	if u := s.Get(models.PackageTypeCask, "qux"); u == nil || u.Cache == 0 {
		t.Fatalf("qux download not measured: %+v", u)
	}
	if u := s.Get(models.PackageTypeFormula, "foo"); u == nil || u.Old == 0 {
		t.Fatalf("foo old version not measured: %+v", u)
	}
	if u := s.Get(models.PackageTypeFormula, "baz"); u == nil || u.Installed != bazBefore.Installed {
		t.Fatalf("baz changed: %+v", u)
	}
	after, _ := s.Totals()
	if after.Formulae <= before.Formulae || after.Cache <= before.Cache {
		t.Errorf("totals not updated: %+v -> %+v", before, after)
	}

	// Cleaned up: the download goes, and qux with it.
	_ = os.Remove(filepath.Join(dirs.Cache, "Cask/qux--2.0.dmg"))
	s.ScanSome([]models.Package{qux})
	if u := s.Get(models.PackageTypeCask, "qux"); u != nil {
		t.Errorf("qux still listed: %+v", u)
	}
}

func TestDiskUsageRackMemo(t *testing.T) {
	root := t.TempDir()
	dirs := brewDirs{Cellar: filepath.Join(root, "Cellar")}
	big := strings.Repeat("x", 64*1024)
	writeFile(t, filepath.Join(dirs.Cellar, "foo/1.0/bin/foo"), big)
	s := NewDiskUsageService()
	s.getDirs = func() brewDirs { return dirs }
	s.flatpaks = nil
	foo := models.Package{Name: "foo", Type: models.PackageTypeFormula, LocallyInstalled: true,
		Formula: &models.Formula{Name: "foo", LinkedKeg: "1.0"}}
	s.Scan([]models.Package{foo}, nil)
	first := s.Get(models.PackageTypeFormula, "foo").Installed

	// A file added inside the version folder is not noticed: versions do
	// not change once installed, so the remembered size is used.
	writeFile(t, filepath.Join(dirs.Cellar, "foo/1.0/bin/extra/x"), big)
	s.Scan([]models.Package{foo}, nil)
	if got := s.Get(models.PackageTypeFormula, "foo").Installed; got != first {
		t.Fatalf("remembered size not used: %d, want %d", got, first)
	}

	// An upgrade adds a version folder: the formula is measured again.
	writeFile(t, filepath.Join(dirs.Cellar, "foo/2.0/bin/foo"), big)
	foo.Formula.LinkedKeg = "2.0"
	s.Scan([]models.Package{foo}, nil)
	u := s.Get(models.PackageTypeFormula, "foo")
	if u.Installed <= first || u.Old <= int64(len(big)) {
		t.Fatalf("not measured again: %+v", u)
	}
}
