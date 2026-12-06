package cmd

import (
	"fmt"
	"runtime/debug"

	"github.com/spf13/cobra"
)

var (
	versionStr = "dev"
	commitStr  = "none"
	dateStr    = "unknown"
)

// SetVersionInfo is called from main with ldflags-stamped values. Fields that
// still hold their defaults are filled from the Go build info, so binaries
// built without the Makefile (such as release assets) report a real version.
func SetVersionInfo(version, commit, date string) {
	bi, _ := debug.ReadBuildInfo()
	version, commit, date = fillFromBuildInfo(version, commit, date, bi)
	versionStr, commitStr, dateStr = version, commit, date
	rootCmd.Version = version
}

// fillFromBuildInfo replaces default ("dev", "none", "unknown") values with
// the module version, VCS revision, and VCS time that go build records.
// Values set through ldflags are kept.
func fillFromBuildInfo(version, commit, date string, bi *debug.BuildInfo) (string, string, string) {
	if bi == nil {
		return version, commit, date
	}
	if version == "dev" && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		version = bi.Main.Version
	}
	for _, s := range bi.Settings {
		switch {
		case s.Key == "vcs.revision" && commit == "none" && s.Value != "":
			commit = s.Value
			if len(commit) > 7 {
				commit = commit[:7]
			}
		case s.Key == "vcs.time" && date == "unknown" && s.Value != "":
			date = s.Value
		}
	}
	return version, commit, date
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print version, commit, and build date",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Printf("gh-repos-hud %s (commit %s, built %s)\n", versionStr, commitStr, dateStr)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
