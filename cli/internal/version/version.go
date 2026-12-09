// Package version holds build-time version metadata for the onepixel CLI.
package version

import (
	"fmt"
	"runtime"
)

// Build metadata variables populated at link time via -ldflags -X.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// BuildInfo describes the CLI binary version and target platform.
type BuildInfo struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	Date      string `json:"date"`
	GoVersion string `json:"go_version"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
}

// Get returns the current BuildInfo snapshot for this binary.
func Get() BuildInfo {
	return BuildInfo{
		Version:   Version,
		Commit:    Commit,
		Date:      Date,
		GoVersion: runtime.Version(),
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}
}

// String formats the build metadata into a single human-readable line.
func String() string {
	info := Get()
	return fmt.Sprintf(
		"onepixel %s (commit %s, built %s, %s %s/%s)",
		info.Version,
		info.Commit,
		info.Date,
		info.GoVersion,
		info.OS,
		info.Arch,
	)
}
