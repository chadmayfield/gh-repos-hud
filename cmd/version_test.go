package cmd

import (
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

func TestFillFromBuildInfo(t *testing.T) {
	release := buildInfo("v0.1.2",
		"vcs.revision", "cec16bd05e7c98d36218a6d25cd467734982a08d",
		"vcs.time", "2026-12-06T18:13:54Z")

	tests := []struct {
		name                string
		version, commit, dt string
		bi                  *debug.BuildInfo
		want                [3]string
	}{
		{
			name:    "release build without ldflags uses build info",
			version: "dev", commit: "none", dt: "unknown",
			bi:   release,
			want: [3]string{"v0.1.2", "cec16bd", "2026-12-06T18:13:54Z"},
		},
		{
			name:    "ldflags values win over build info",
			version: "v9.9.9", commit: "abc1234", dt: "2026-01-01T00:00:00Z",
			bi:   release,
			want: [3]string{"v9.9.9", "abc1234", "2026-01-01T00:00:00Z"},
		},
		{
			name:    "devel main version keeps dev but fills vcs fields",
			version: "dev", commit: "none", dt: "unknown",
			bi: buildInfo("(devel)",
				"vcs.revision", "cec16bd05e7c98d36218a6d25cd467734982a08d",
				"vcs.time", "2026-12-06T18:13:54Z"),
			want: [3]string{"dev", "cec16bd", "2026-12-06T18:13:54Z"},
		},
		{
			name:    "no vcs settings leaves commit and date",
			version: "dev", commit: "none", dt: "unknown",
			bi:   buildInfo("v0.1.2"),
			want: [3]string{"v0.1.2", "none", "unknown"},
		},
		{
			name:    "short revision is kept whole",
			version: "dev", commit: "none", dt: "unknown",
			bi:   buildInfo("", "vcs.revision", "abc"),
			want: [3]string{"dev", "abc", "unknown"},
		},
		{
			name:    "nil build info changes nothing",
			version: "dev", commit: "none", dt: "unknown",
			bi:   nil,
			want: [3]string{"dev", "none", "unknown"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v, c, d := fillFromBuildInfo(tc.version, tc.commit, tc.dt, tc.bi)
			if got := [3]string{v, c, d}; got != tc.want {
				t.Errorf("fillFromBuildInfo() = %q, want %q", got, tc.want)
			}
		})
	}
}
