package models

import (
	"encoding/json"
	"testing"
)

func TestPlatform(t *testing.T) {
	formula := func(js string) *Package {
		var f Formula
		if err := json.Unmarshal([]byte(js), &f); err != nil {
			t.Fatal(err)
		}
		return &Package{Type: PackageTypeFormula, Formula: &f}
	}
	cask := func(js string) *Package {
		var c Cask
		if err := json.Unmarshal([]byte(js), &c); err != nil {
			t.Fatal(err)
		}
		return &Package{Type: PackageTypeCask, Cask: &c}
	}
	tests := []struct {
		name string
		pkg  *Package
		want string
	}{
		{"plain formula", formula(`{"requirements":[]}`), ""},
		{"formula needing xcode only", formula(`{"requirements":[{"name":"xcode"}]}`), ""},
		{"macOS formula", formula(`{"requirements":[{"name":"macos","version":"26"}]}`), PlatformMacOS},
		{"Linux formula", formula(`{"requirements":[{"name":"linux"}]}`), PlatformLinux},
		{"Linux kernel formula", formula(`{"requirements":[{"name":"linuxkernel"}]}`), PlatformLinux},
		{"cask depending on macOS", cask(`{"depends_on":{"macos":{}},"artifacts":[]}`), PlatformMacOS},
		{"cask depending on Linux", cask(`{"depends_on":{"linux":true},"artifacts":[]}`), PlatformLinux},
		{"cask with an app", cask(`{"depends_on":{},"artifacts":[{"app":["X.app"]}]}`), PlatformMacOS},
		{"cask with an installer", cask(`{"depends_on":{},"artifacts":[{"pkg":["x.pkg"]}]}`), PlatformMacOS},
		{"font cask", cask(`{"depends_on":{},"artifacts":[{"font":["x.ttf"]},{"zap":[]}]}`), ""},
		{"binary cask", cask(`{"depends_on":{},"artifacts":[{"binary":["op"]}]}`), ""},
		{"flatpak", &Package{Type: PackageTypeFlatpak}, ""},
	}
	for _, tt := range tests {
		if got := tt.pkg.Platform(); got != tt.want {
			t.Errorf("%s: Platform() = %q, want %q", tt.name, got, tt.want)
		}
	}

	mac := cask(`{"depends_on":{"macos":{}},"artifacts":[]}`)
	if mac.AvailableOn("linux") || !mac.AvailableOn("darwin") {
		t.Error("macOS cask availability wrong")
	}
	lin := formula(`{"requirements":[{"name":"linux"}]}`)
	if lin.AvailableOn("darwin") || !lin.AvailableOn("linux") {
		t.Error("Linux formula availability wrong")
	}
}
