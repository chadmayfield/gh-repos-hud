package cmd

import (
	"bytes"
	"runtime/debug"
	"testing"
)

func buildInfo(mainVersion string, settings ...string) *debug.BuildInfo {
	bi := &debug.BuildInfo{Main: debug.Module{Path: "github.com/chadmayfield/gh-repos-hud", Version: mainVersion}}
	for i := 0; i+1 < len(settings); i += 2 {
		bi.Settings = append(bi.Settings, debug.BuildSetting{Key: settings[i], Value: settings[i+1]})
	}
	return bi
}

// releaseBuildInfo matches `go version -m` on the published v0.1.2 asset.
func releaseBuildInfo() *debug.BuildInfo {
	return buildInfo("v0.1.2",
		"vcs.revision", "cec16bd05e7c98d36218a6d25cd467734982a08d",
		"vcs.time", "2026-12-06T18:13:54Z")
}

// withBuildInfo replaces readBuildInfo for one test.
func withBuildInfo(t *testing.T, bi *debug.BuildInfo) {
	t.Helper()
	orig := readBuildInfo
	readBuildInfo = func() (*debug.BuildInfo, bool) { return bi, bi != nil }
	t.Cleanup(func() { readBuildInfo = orig })
}

func TestFillFromBuildInfo(t *testing.T) {
	defaults := versionInfo{Version: "dev", Commit: "none", Date: "unknown"}

	tests := []struct {
		name string
		in   versionInfo
		bi   *debug.BuildInfo
		want versionInfo
	}{
		{
			name: "release build without ldflags uses build info",
			in:   defaults,
			bi:   releaseBuildInfo(),
			want: versionInfo{Version: "v0.1.2", Commit: "cec16bd", Date: "2026-12-06T18:13:54Z", DateIsCommit: true},
		},
		{
			name: "ldflags values win over build info",
			in:   versionInfo{Version: "v9.9.9", Commit: "abc1234", Date: "2026-01-01T00:00:00Z"},
			bi:   releaseBuildInfo(),
			want: versionInfo{Version: "v9.9.9", Commit: "abc1234", Date: "2026-01-01T00:00:00Z"},
		},
		{
			name: "devel main version keeps dev but fills vcs fields",
			in:   defaults,
			bi: buildInfo("(devel)",
				"vcs.revision", "cec16bd05e7c98d36218a6d25cd467734982a08d",
				"vcs.time", "2026-12-06T18:13:54Z"),
			want: versionInfo{Version: "dev", Commit: "cec16bd", Date: "2026-12-06T18:13:54Z", DateIsCommit: true},
		},
		{
			name: "dirty and pseudo versions pass through unchanged",
			in:   defaults,
			bi:   buildInfo("v0.1.3-0.20261206195258-362ff2c99242+dirty"),
			want: versionInfo{Version: "v0.1.3-0.20261206195258-362ff2c99242+dirty", Commit: "none", Date: "unknown"},
		},
		{
			name: "empty vcs values are ignored",
			in:   defaults,
			bi:   buildInfo("v0.1.2", "vcs.revision", "", "vcs.time", ""),
			want: versionInfo{Version: "v0.1.2", Commit: "none", Date: "unknown"},
		},
		{
			name: "seven character revision is kept whole",
			in:   defaults,
			bi:   buildInfo("", "vcs.revision", "abcdef1"),
			want: versionInfo{Version: "dev", Commit: "abcdef1", Date: "unknown"},
		},
		{
			name: "short revision is kept whole",
			in:   defaults,
			bi:   buildInfo("", "vcs.revision", "abc"),
			want: versionInfo{Version: "dev", Commit: "abc", Date: "unknown"},
		},
		{
			name: "empty ldflags values count as unset",
			in:   versionInfo{},
			bi:   releaseBuildInfo(),
			want: versionInfo{Version: "v0.1.2", Commit: "cec16bd", Date: "2026-12-06T18:13:54Z", DateIsCommit: true},
		},
		{
			name: "empty ldflags values without build info fall back to defaults",
			in:   versionInfo{},
			bi:   nil,
			want: defaults,
		},
		{
			name: "nil build info changes nothing",
			in:   defaults,
			bi:   nil,
			want: defaults,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := fillFromBuildInfo(tc.in, tc.bi); got != tc.want {
				t.Errorf("fillFromBuildInfo() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestSetVersionInfoReadsBuildInfo(t *testing.T) {
	withBuildInfo(t, releaseBuildInfo())
	SetVersionInfo("dev", "none", "unknown")
	if rootCmd.Version != "v0.1.2" {
		t.Errorf("rootCmd.Version = %q, want v0.1.2", rootCmd.Version)
	}
	if info.Commit != "cec16bd" || info.Date != "2026-12-06T18:13:54Z" || !info.DateIsCommit {
		t.Errorf("info = %+v", info)
	}
}

func TestSetVersionInfoEmptyKeepsVersionFlag(t *testing.T) {
	withBuildInfo(t, nil)
	SetVersionInfo("", "", "")
	if rootCmd.Version != "dev" {
		t.Errorf("rootCmd.Version = %q, want dev so cobra keeps --version", rootCmd.Version)
	}
}

func TestVersionCommandLabelsDate(t *testing.T) {
	tests := []struct {
		name                  string
		bi                    *debug.BuildInfo
		version, commit, date string
		want                  string
	}{
		{
			name:    "date from build info is the commit time",
			bi:      releaseBuildInfo(),
			version: "dev", commit: "none", date: "unknown",
			want: "gh-repos-hud v0.1.2 (commit cec16bd, committed 2026-12-06T18:13:54Z)\n",
		},
		{
			name:    "date from ldflags is the build time",
			bi:      releaseBuildInfo(),
			version: "v0.1.2", commit: "cec16bd", date: "2026-12-07T09:00:00Z",
			want: "gh-repos-hud v0.1.2 (commit cec16bd, built 2026-12-07T09:00:00Z)\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			withBuildInfo(t, tc.bi)
			SetVersionInfo(tc.version, tc.commit, tc.date)
			var out bytes.Buffer
			versionCmd.SetOut(&out)
			t.Cleanup(func() { versionCmd.SetOut(nil) })
			if err := versionCmd.RunE(versionCmd, nil); err != nil {
				t.Fatal(err)
			}
			if out.String() != tc.want {
				t.Errorf("output = %q, want %q", out.String(), tc.want)
			}
		})
	}
}
