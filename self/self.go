package self

import (
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

// DO NOT TOUCH THESE. These are set by build flags. Renaming will break apps.
var (
	version string
	commit  string
	date    string
	channel string
)

const devVersion = "dev"

// ReleaseChannel is the kind of build an app is.
type ReleaseChannel string

const (
	// Dev is any build that isn't from a version tag.
	Dev ReleaseChannel = "dev"

	// Nightly is for builds built nightly from the latest code.
	Nightly ReleaseChannel = "nightly"

	// PreRelease is for builds distributed prior to the official release.
	PreRelease ReleaseChannel = "pre-release"

	// RC is for release candidate builds.
	RC ReleaseChannel = "rc"

	// Release is the channel for official stable release builds.
	Release ReleaseChannel = "release"
)

type details struct {
	version string
	commit  string
	date    time.Time
	channel ReleaseChannel
}

var current = sync.OnceValue(
	func() details {
		info, ok := debug.ReadBuildInfo()

		if !ok {
			info = &debug.BuildInfo{}
		}

		return newDetails(version, commit, date, channel, info)
	},
)

// Version returns the app's version, such as "v1.2.0", or "dev" if it has none.
func Version() string {
	return current().version
}

// Commit returns the Git commit the app was built from, or "" if it's unknown.
func Commit() string {
	return current().commit
}

// Date returns the date given in the build flags, or the commit's date if there is none. It's zero if both are unknown.
func Date() time.Time {
	return current().date
}

// Channel returns the channel given in the build flags. If there is none, or it isn't a known ReleaseChannel, the
// channel is worked out from the version.
func Channel() ReleaseChannel {
	return current().channel
}

func newDetails(version, commit, date, channel string, info *debug.BuildInfo) details {
	recorded := make(map[string]string, len(info.Settings))
	for _, setting := range info.Settings {
		recorded[setting.Key] = setting.Value
	}

	if version == "" && info.Main.Version != "(devel)" {
		version = info.Main.Version
	}

	if version == "" {
		version = devVersion
	}

	if commit == "" {
		commit = recorded["vcs.revision"]
	}

	built, err := time.Parse(time.RFC3339, date)
	if err != nil {
		built, _ = time.Parse(time.RFC3339, recorded["vcs.time"])
	}

	d := details{
		version: addV(version),
		commit:  commit,
		date:    built,
		channel: ReleaseChannel(channel),
	}

	switch d.channel {
	case Dev, Nightly, PreRelease, RC, Release:
	default:
		d.channel = channelOf(d.version)
	}

	return d
}

func channelOf(version string) ReleaseChannel {
	pre := strings.ToLower(semver.Prerelease(version))

	switch {
	case !semver.IsValid(version), module.IsPseudoVersion(version), semver.Build(version) == "+dirty":
		return Dev
	case pre == "":
		return Release
	case strings.HasPrefix(pre, "-nightly"):
		return Nightly
	case strings.HasPrefix(pre, "-rc"):
		return RC
	default:
		return PreRelease
	}
}

func addV(version string) string {
	if !strings.HasPrefix(version, "v") && semver.IsValid("v"+version) {
		return "v" + version
	}

	return version
}
