package main

import "runtime/debug"

// programVersion is the version musikant version prints. Go stamps it into the
// binary as a semantic version: the module version for go install
// ...@v1.2.0, and for a build in a git checkout the tag of the commit
// (v1.2.0), or a pseudo-version after it (v1.2.1-0.20261211002819-d175a33ccee3),
// with +dirty when there are uncommitted changes. Without git it is "dev".
func programVersion() string {
	info, _ := debug.ReadBuildInfo()
	return versionFrom(info)
}

func versionFrom(info *debug.BuildInfo) string {
	// "(devel)" is the main module built without version control data.
	if info == nil || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "dev"
	}
	return info.Main.Version
}
