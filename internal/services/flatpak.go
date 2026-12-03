package services

import (
	"io"
	"os/exec"
	"strconv"
	"strings"

	"bbrew/internal/models"
)

// FlatpakServiceInterface defines the contract for Flatpak operations.
type FlatpakServiceInterface interface {
	IsFlatpakInstalled() bool
	EnsureFlathubRemote(output io.Writer) error
	GetInstalledPackages() (map[string]bool, error)
	// InstalledDetails lists installed apps and runtimes with their sizes,
	// for both the user and the system installation.
	InstalledDetails() []models.FlatpakInstall
	GetRemoteMetadata() (map[string]models.Package, error)
	InstallPackage(info models.Package, output io.Writer) error
	RemovePackage(info models.Package, output io.Writer) error
	UpdatePackage(info models.Package, output io.Writer) error
	UpdateAllPackages(output io.Writer) error
}

// FlatpakService implements FlatpakServiceInterface.
type FlatpakService struct {
	cachedMetadata map[string]models.Package
}

// NewFlatpakService creates a new instance of FlatpakService.
var NewFlatpakService = func() FlatpakServiceInterface {
	return &FlatpakService{}
}

// IsFlatpakInstalled checks if the flatpak binary exists in the PATH.
func (s *FlatpakService) IsFlatpakInstalled() bool {
	_, err := exec.LookPath("flatpak")
	return err == nil
}

// EnsureFlathubRemote ensures flathub is available as a user-level remote.
// Even if flathub exists at system level, --user installs need a user-level remote.
func (s *FlatpakService) EnsureFlathubRemote(output io.Writer) error {
	checkCmd := exec.Command("flatpak", "remote-list", "--user")
	checkOutput, err := checkCmd.Output()
	if err == nil && strings.Contains(string(checkOutput), "flathub") {
		return nil
	}

	addCmd := exec.Command("flatpak", "remote-add", "--user", "--if-not-exists", "flathub", "https://dl.flathub.org/repo/flathub.flatpakrepo")
	return ExecuteCommand(addCmd, output)
}

// GetInstalledPackages returns a map of installed Flatpak application IDs (both user and system).
func (s *FlatpakService) GetInstalledPackages() (map[string]bool, error) {
	installed := make(map[string]bool)

	for _, scope := range []string{"--user", "--system"} {
		cmd := exec.Command("flatpak", "list", scope, "--app", "--columns=application") // #nosec G204 - scope is a hardcoded constant
		output, err := cmd.Output()
		if err != nil {
			continue
		}
		for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
			if id := strings.TrimSpace(line); id != "" {
				installed[id] = true
			}
		}
	}

	return installed, nil
}

// InstalledDetails lists installed apps and runtimes, user and system.
func (s *FlatpakService) InstalledDetails() []models.FlatpakInstall {
	return listFlatpakInstalls()
}

// listFlatpakInstalls runs `flatpak list` for apps and runtimes in both
// installations. It returns nil when flatpak is not available.
func listFlatpakInstalls() []models.FlatpakInstall {
	if _, err := exec.LookPath("flatpak"); err != nil {
		return nil
	}
	var all []models.FlatpakInstall
	for _, scope := range []string{"--user", "--system"} {
		for _, kind := range []string{"--app", "--runtime"} {
			cmd := exec.Command("flatpak", "list", scope, kind, // #nosec G204 - fixed arguments
				"--columns=application,branch,version,size,runtime")
			out, err := cmd.Output()
			if err != nil {
				continue
			}
			all = append(all, parseFlatpakList(string(out), kind == "--app", scope == "--system")...)
		}
	}
	return all
}

// parseFlatpakList reads `flatpak list --columns=application,branch,version,
// size,runtime` output: tab separated, one install per line.
func parseFlatpakList(out string, isApp, system bool) []models.FlatpakInstall {
	var list []models.FlatpakInstall
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(line, "\t")
		if len(f) < 4 || strings.TrimSpace(f[0]) == "" {
			continue
		}
		in := models.FlatpakInstall{
			ID: strings.TrimSpace(f[0]), Branch: strings.TrimSpace(f[1]),
			Version: strings.TrimSpace(f[2]), Size: parseFlatpakSize(f[3]),
			IsApp: isApp, System: system,
		}
		if len(f) > 4 {
			in.Runtime = strings.TrimSpace(f[4])
		}
		list = append(list, in)
	}
	return list
}

// parseFlatpakSize reads a size as flatpak prints it (GLib's g_format_size:
// decimal units, a non-breaking space), e.g. "5.2 MB" or "803 bytes".
// Unknown text gives 0.
func parseFlatpakSize(text string) int64 {
	fields := strings.Fields(strings.ReplaceAll(text, "\u00a0", " "))
	if len(fields) == 0 {
		return 0
	}
	n, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0
	}
	unit := "bytes"
	if len(fields) > 1 {
		unit = fields[1]
	}
	mult := map[string]float64{
		"byte": 1, "bytes": 1, "kB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12,
	}[unit]
	return int64(n * mult)
}

// runtimeID returns the ID and branch of a runtime ref such as
// org.gnome.Platform/aarch64/51.
func runtimeID(ref string) (id, branch string) {
	parts := strings.Split(ref, "/")
	if len(parts) == 3 {
		return parts[0], parts[2]
	}
	return ref, ""
}

// GetRemoteMetadata fetches metadata (name, version, description) for all applications in Flathub.
// Results are cached in memory to avoid repeated expensive `flatpak remote-ls` calls.
func (s *FlatpakService) GetRemoteMetadata() (map[string]models.Package, error) {
	if s.cachedMetadata != nil {
		return s.cachedMetadata, nil
	}

	cmd := exec.Command("flatpak", "remote-ls", "--user", "flathub", "--app", "--columns=application,name,version,description")
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	metadata := make(map[string]models.Package)
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	for _, line := range lines {
		parts := strings.Split(line, "\t")
		if len(parts) >= 1 {
			id := strings.TrimSpace(parts[0])
			name := id
			version := ""
			desc := ""

			if len(parts) >= 2 {
				name = strings.TrimSpace(parts[1])
			}
			if len(parts) >= 3 {
				version = strings.TrimSpace(parts[2])
			}
			if len(parts) >= 4 {
				desc = strings.TrimSpace(parts[3])
			}

			metadata[id] = models.Package{
				Name:        id,
				DisplayName: name,
				Version:     version,
				Description: desc,
				Type:        models.PackageTypeFlatpak,
			}
		}
	}

	s.cachedMetadata = metadata
	return metadata, nil
}

// InstallPackage installs a Flatpak from Flathub.
func (s *FlatpakService) InstallPackage(info models.Package, output io.Writer) error {
	cmd := exec.Command("flatpak", "install", "--user", "-y", "flathub", info.Name) // #nosec G204
	return ExecuteCommand(cmd, output)
}

// RemovePackage uninstalls a Flatpak.
func (s *FlatpakService) RemovePackage(info models.Package, output io.Writer) error {
	cmd := exec.Command("flatpak", "uninstall", "--user", "-y", info.Name) // #nosec G204
	return ExecuteCommand(cmd, output)
}

// UpdatePackage updates a specific Flatpak.
func (s *FlatpakService) UpdatePackage(info models.Package, output io.Writer) error {
	cmd := exec.Command("flatpak", "update", "--user", "-y", info.Name) // #nosec G204
	return ExecuteCommand(cmd, output)
}

// UpdateAllPackages updates all installed user-level Flatpak applications.
func (s *FlatpakService) UpdateAllPackages(output io.Writer) error {
	cmd := exec.Command("flatpak", "update", "--user", "-y") // #nosec G204
	return ExecuteCommand(cmd, output)
}
