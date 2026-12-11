package main

import "runtime/debug"

// version is the program version. A release build stamps it with -ldflags "-X main.version=v1.2.3"; when nothing was
// stamped, init settles it from the build information Go records in every binary.
var version string

func init() {
	info, _ := debug.ReadBuildInfo() // nil when the binary carries no build information
	version = programVersion(version, info)
}

// programVersion is the version the program reports: the stamped one, else the module version Go recorded (v1.0.0 for
// `go install …@v1.0.0`, a pseudo-version for a build inside a checkout), else "dev" with the commit it was built from,
// else plain "dev".
func programVersion(stamped string, info *debug.BuildInfo) string {
	if stamped != "" {
		return stamped
	}
	if info == nil {
		return "dev"
	}
	if info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	revision, modified := "", false
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			modified = setting.Value == "true"
		}
	}
	if revision == "" {
		return "dev"
	}
	if len(revision) > 12 {
		revision = revision[:12]
	}
	if modified {
		return "dev-" + revision + "-dirty"
	}
	return "dev-" + revision
}
