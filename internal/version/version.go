package version

import (
	"fmt"
	"runtime/debug"
)

var (
	Version = "0.0.0-dev"
	Commit  = "unknown"
	Date    = "unknown"
)

type Info struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Date    string `json:"date"`
}

// Current returns the release version stamped at build time. A plain
// "go install ...@vX.Y.Z" build has no stamp, so it falls back to the module
// version Go records in the binary.
func Current() Info {
	info := Info{Version: Version, Commit: Commit, Date: Date}
	if info.Version != "0.0.0-dev" {
		return info
	}
	build, ok := debug.ReadBuildInfo()
	if !ok {
		return info
	}
	if v := build.Main.Version; v != "" && v != "(devel)" {
		info.Version = v[1:]
		if v[0] != 'v' {
			info.Version = v
		}
	}
	for _, setting := range build.Settings {
		switch setting.Key {
		case "vcs.revision":
			if info.Commit == "unknown" {
				info.Commit = setting.Value
			}
		case "vcs.time":
			if info.Date == "unknown" {
				info.Date = setting.Value
			}
		}
	}
	return info
}

func (i Info) String() string {
	return fmt.Sprintf("nb version %s (%s)", i.Version, i.Commit)
}
