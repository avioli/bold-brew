package services

import (
	"encoding/json"
	"net/http"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// macOSCodenames maps macOS major versions to the names Homebrew uses in
// bottle tags (Homebrew's MacOSVersion::SYMBOLS), newest first.
var macOSCodenames = []struct {
	major int
	name  string
}{
	{26, "tahoe"}, {15, "sequoia"}, {14, "sonoma"}, {13, "ventura"},
	{12, "monterey"}, {11, "big_sur"},
}

// platformBottleTag is Homebrew's bottle tag for this machine, e.g.
// "arm64_sequoia", "sonoma" (Intel) or "x86_64_linux"; "" when unknown.
var platformBottleTag = sync.OnceValue(func() string {
	arch := map[string]string{"arm64": "arm64", "amd64": "x86_64"}[runtime.GOARCH]
	switch runtime.GOOS {
	case "linux":
		if arch == "" {
			return ""
		}
		return arch + "_linux"
	case "darwin":
		out, err := exec.Command("sw_vers", "-productVersion").Output()
		if err != nil {
			return ""
		}
		major, _ := strconv.Atoi(strings.SplitN(strings.TrimSpace(string(out)), ".", 2)[0])
		return macBottleTag(arch, major)
	}
	return ""
})

// macBottleTag builds a macOS bottle tag: the codename, prefixed with
// "arm64_" on Apple Silicon. A version newer than the list uses the newest
// name; Homebrew falls back to older bottles anyway (see bottleFor).
func macBottleTag(arch string, major int) string {
	name := ""
	for _, c := range macOSCodenames {
		if major >= c.major {
			name = c.name
			break
		}
	}
	if name == "" {
		return ""
	}
	if arch == "arm64" {
		return "arm64_" + name
	}
	return name
}

// bottleFallbacks lists the tags a machine with tag can install, best
// first: its own, then older macOS versions of the same architecture (as
// Homebrew does), then "all" (bottles for every platform).
func bottleFallbacks(tag string) []string {
	tags := []string{tag}
	arm := strings.HasPrefix(tag, "arm64_")
	name := strings.TrimPrefix(tag, "arm64_")
	for i, c := range macOSCodenames {
		if c.name != name {
			continue
		}
		for _, older := range macOSCodenames[i+1:] {
			if arm {
				tags = append(tags, "arm64_"+older.name)
			} else {
				tags = append(tags, older.name)
			}
		}
	}
	return append(tags, "all")
}

// parseOCIBottleSize reads the size of the bottle for tag from a Homebrew
// image index: each manifest's org.opencontainers.image.ref.name ends in
// its bottle tag, and sh.brew.bottle.size is the download size. 0 when no
// bottle fits.
func parseOCIBottleSize(data []byte, tag string) int64 {
	if tag == "" {
		return 0
	}
	var index struct {
		Manifests []struct {
			Annotations map[string]string `json:"annotations"`
		} `json:"manifests"`
	}
	if json.Unmarshal(data, &index) != nil {
		return 0
	}
	sizes := map[string]int64{}
	for _, m := range index.Manifests {
		ref := m.Annotations["org.opencontainers.image.ref.name"]
		n, err := strconv.ParseInt(m.Annotations["sh.brew.bottle.size"], 10, 64)
		if i := strings.LastIndex(ref, "."); i >= 0 && err == nil {
			sizes[ref[i+1:]] = n
		}
	}
	for _, t := range bottleFallbacks(tag) {
		if n, ok := sizes[t]; ok {
			return n
		}
	}
	return 0
}

// downloadSize reads the size of a download from a HEAD response
// (Content-Length) or a one byte ranged GET (the total in Content-Range).
func downloadSize(method string, resp *http.Response) int64 {
	if method == http.MethodHead {
		return max(resp.ContentLength, 0)
	}
	// "bytes 0-0/12345"
	if _, total, ok := strings.Cut(resp.Header.Get("Content-Range"), "/"); ok {
		if n, err := strconv.ParseInt(total, 10, 64); err == nil {
			return n
		}
	}
	return 0
}
