package cmd

import (
	"fmt"
	"runtime/debug"

	"github.com/spf13/cobra"
)

// versionInfo is what the version command prints.
type versionInfo struct {
	Version, Commit, Date string
	DateIsCommit          bool
}

var info = versionInfo{Version: "dev", Commit: "none", Date: "unknown"}

// readBuildInfo is replaced in tests.
var readBuildInfo = debug.ReadBuildInfo

// SetVersionInfo is called from main with ldflags-stamped values. Fields that
// still hold their defaults are filled from the Go build info, so binaries
// built without the Makefile (such as release assets) report a real version.
func SetVersionInfo(version, commit, date string) {
	bi, _ := readBuildInfo()
	info = fillFromBuildInfo(versionInfo{Version: version, Commit: commit, Date: date}, bi)
	rootCmd.Version = info.Version
}

// fillFromBuildInfo replaces default ("dev", "none", "unknown") or empty
// values with the module version, VCS revision, and VCS commit time that go
// build records. Values set through ldflags are kept.
func fillFromBuildInfo(v versionInfo, bi *debug.BuildInfo) versionInfo {
	if v.Version == "" {
		v.Version = "dev"
	}
	if v.Commit == "" {
		v.Commit = "none"
	}
	if v.Date == "" {
		v.Date = "unknown"
	}
	if bi == nil {
		return v
	}
	if v.Version == "dev" && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		v.Version = bi.Main.Version
	}
	for _, s := range bi.Settings {
		switch {
		case s.Key == "vcs.revision" && v.Commit == "none" && s.Value != "":
			v.Commit = s.Value
			if len(v.Commit) > 7 {
				v.Commit = v.Commit[:7]
			}
		case s.Key == "vcs.time" && v.Date == "unknown" && s.Value != "":
			v.Date = s.Value
			v.DateIsCommit = true
		}
	}
	return v
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print version, commit, and build or commit date",
	RunE: func(cmd *cobra.Command, args []string) error {
		// Without ldflags the date is the commit time from the build info,
		// not the build time, so label it as such.
		label := "built"
		if info.DateIsCommit {
			label = "committed"
		}
		_, err := fmt.Fprintf(cmd.OutOrStdout(), "gh-repos-hud %s (commit %s, %s %s)\n",
			info.Version, info.Commit, label, info.Date)
		return err
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
