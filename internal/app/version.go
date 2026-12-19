package app

import "runtime/debug"

// releaseVersion is set by the release build (goreleaser, with -ldflags
// -X): there the checkout also holds the files goreleaser writes, and Go
// would stamp the tag as +dirty.
var releaseVersion string

// version is the version musikant version prints. Go stamps it into the
// binary as a semantic version: the module version for go install
// ...@v1.2.0, and for a build in a git checkout the tag of the commit
// (v1.2.0), or a pseudo-version after it (v1.2.1-0.20261211002819-d175a33ccee3),
// with +dirty when there are uncommitted changes. Without git it is "dev".
// A release build sets it with releaseVersion.
func version() string {
	info, _ := debug.ReadBuildInfo()
	return versionFrom(releaseVersion, info)
}

func versionFrom(release string, info *debug.BuildInfo) string {
	if release != "" {
		return release
	}
	// "(devel)" is the main module built without version control data.
	if info == nil || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "dev"
	}
	return info.Main.Version
}
