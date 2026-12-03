package models

// Operating systems a package can be limited to, as returned by Platform.
const (
	PlatformMacOS = "macos"
	PlatformLinux = "linux"
)

// macOnlyArtifacts are cask artifacts that only install on macOS.
var macOnlyArtifacts = []string{"app", "pkg", "prefpane", "qlplugin", "suite"}

// Platform returns the operating system the package is limited to:
// PlatformMacOS, PlatformLinux, or "" when it is not limited.
//
// Formulae declare it as a "macos" or "linux" requirement. Casks declare it
// in depends_on; a cask without one but with an app or installer package
// still only installs on macOS.
func (p *Package) Platform() string {
	switch {
	case p.Formula != nil:
		for _, r := range p.Formula.Requirements {
			m, _ := r.(map[string]any)
			switch m["name"] {
			case "macos":
				return PlatformMacOS
			case "linux", "linuxkernel":
				return PlatformLinux
			}
		}
	case p.Cask != nil:
		switch {
		case p.Cask.DependsOn.MacOS:
			return PlatformMacOS
		case p.Cask.DependsOn.Linux:
			return PlatformLinux
		}
		for _, a := range p.Cask.Artifacts {
			for _, kind := range macOnlyArtifacts {
				if _, ok := a[kind]; ok {
					return PlatformMacOS
				}
			}
		}
	}
	return ""
}

// AvailableOn reports whether the package can be installed on goos (a
// runtime.GOOS value).
func (p *Package) AvailableOn(goos string) bool {
	switch p.Platform() {
	case PlatformMacOS:
		return goos == "darwin"
	case PlatformLinux:
		return goos == "linux"
	}
	return true
}
