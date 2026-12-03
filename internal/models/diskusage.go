package models

// SizedPath is one measured location on disk.
type SizedPath struct {
	Path  string
	Bytes int64
	Label string // e.g. a version, "current" or "old"
}

// DiskUsage is the disk space a package takes. All sizes are allocated
// bytes (like du), with hard links counted once.
type DiskUsage struct {
	Installed int64 // formula kegs (all versions); cask Caskroom entry plus installed artifacts
	Old       int64 // formula kegs other than the current one (part of Installed)
	Cache     int64 // downloads in the Homebrew cache
	AppData   int64 // cask zap paths: settings, caches and support files the app created

	InstalledPaths []SizedPath
	CachePaths     []SizedPath
	AppDataPaths   []SizedPath

	Skipped    []string // paths left out to avoid macOS privacy prompts
	Unreadable int      // files or directories that could not be read without more permissions
	PkgFiles   bool     // the cask runs a .pkg installer whose files are not measured

	// Flatpak apps: the runtime they use, shared with other apps and not
	// part of Installed.
	Runtime     string // e.g. org.gnome.Platform/aarch64/51
	RuntimeSize int64
}

// DiskTotals sums disk usage over all packages.
type DiskTotals struct {
	Formulae   int64 // Cellar, all versions
	Old        int64 // old formula versions (part of Formulae)
	Casks      int64 // Caskroom and installed cask artifacts
	AppData    int64 // cask zap paths
	Cache      int64 // whole Homebrew cache
	CacheOther int64 // cache not attributed to a package (API data, orphans, ...)

	Flatpak         int64 // installed Flatpak apps
	FlatpakData     int64 // their data in ~/.var/app
	FlatpakRuntimes int64 // runtimes and extensions, each counted once

	Unreadable int
}

// FlatpakInstall is one installed Flatpak app or runtime, as `flatpak list`
// reports it.
type FlatpakInstall struct {
	ID      string // application or runtime ID, e.g. org.gnome.Calculator
	Branch  string // e.g. stable, or 51 for a runtime
	Version string // may be empty, mostly for runtimes
	Size    int64  // installed size in bytes, as flatpak counts it
	Runtime string // for an app, the runtime ref it uses, e.g. org.gnome.Platform/aarch64/51
	IsApp   bool   // false for runtimes and extensions
	System  bool   // installed system-wide rather than for the user
}
