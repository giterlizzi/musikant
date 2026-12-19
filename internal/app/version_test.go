package app

import (
	"runtime/debug"
	"testing"
)

func TestVersionFrom(t *testing.T) {
	tests := []struct {
		name    string
		release string
		info    *debug.BuildInfo
		want    string
	}{
		{"no build info", "", nil, "dev"},
		{"no version", "", &debug.BuildInfo{}, "dev"},
		{"no version control", "", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, "dev"},
		{"tag", "", &debug.BuildInfo{Main: debug.Module{Version: "v1.2.0"}}, "v1.2.0"},
		{"uncommitted changes", "", &debug.BuildInfo{Main: debug.Module{Version: "v1.2.0+dirty"}}, "v1.2.0+dirty"},
		{"after the tag", "", &debug.BuildInfo{Main: debug.Module{Version: "v1.2.1-0.20261211002819-d175a33ccee3"}}, "v1.2.1-0.20261211002819-d175a33ccee3"},
		{"release build", "v1.2.0", &debug.BuildInfo{Main: debug.Module{Version: "v1.2.0+dirty"}}, "v1.2.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := versionFrom(tt.release, tt.info); got != tt.want {
				t.Errorf("versionFrom() = %q, want %q", got, tt.want)
			}
		})
	}
}
