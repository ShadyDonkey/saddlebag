package self

import (
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

func TestBuildFlagsWin(t *testing.T) {
	info := &debug.BuildInfo{
		Main: debug.Module{Version: "v1.0.0"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "aaa"},
			{Key: "vcs.time", Value: "2026-01-01T00:00:00Z"},
		},
	}

	for name, test := range map[string]struct {
		got, want details
	}{
		"all flags": {
			newDetails("1.2.0", "bbb", "2026-02-02T00:00:00Z", "dev", info),
			details{"v1.2.0", "bbb", time.Date(2026, 2, 2, 0, 0, 0, 0, time.UTC), Dev},
		},
		"no flags": {
			newDetails("", "", "", "", info),
			details{"v1.0.0", "aaa", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Release},
		},
		"unknown channel and date": {
			newDetails("v1.2.0-rc.1", "bbb", "today", "beta", info),
			details{"v1.2.0-rc.1", "bbb", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), RC},
		},
		"nothing known": {
			newDetails("", "", "", "", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}),
			details{version: "dev", channel: Dev},
		},
	} {
		if test.got != test.want {
			t.Errorf("%s: got %v, want %v", name, test.got, test.want)
		}
	}
}

func TestChannelOf(t *testing.T) {
	for version, want := range map[string]ReleaseChannel{
		"v1.2.0":                  Release,
		"v1.2.0-rc.1":             RC,
		"v1.2.0-beta":             PreRelease,
		"v1.2.0-alpha.1":          PreRelease,
		"v1.2.0-rc1":              RC,
		"v1.2.0-RC.1":             RC,
		"v1.3.0-nightly.20261231": Nightly,
		"v1.2.1-SNAPSHOT-abc123":  PreRelease,
		"v1.2.0-rc.1.0.20261231120000-abcdefabcdef": Dev,
		"v1.2.1-0.20261231120000-abcdefabcdef":      Dev,
		"v1.2.0+dirty":                              Dev,
		"dev":                                       Dev,
		"nightly":                                   Dev,
	} {
		if got := channelOf(version); got != want {
			t.Errorf("%s: got %s, want %s", version, got, want)
		}
	}
}

// newDetails lists the channels it accepts, so a new one is ignored until it's added there.
func TestChannelFlags(t *testing.T) {
	for _, want := range []ReleaseChannel{Dev, Nightly, PreRelease, RC, Release} {
		// The version alone would give a different channel.
		version := "v1.2.0"
		if want == Release {
			version = "dev"
		}

		if got := newDetails(version, "", "", string(want), &debug.BuildInfo{}).channel; got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

// Go ignores a build flag whose path is wrong, so this builds a real app to check the paths in the README.
func TestBuildFlagPaths(t *testing.T) {
	app := filepath.Join(t.TempDir(), "app")

	const path = "-X github.com/ShadyDonkey/saddlebag/self."

	flags := path + "version=1.2.0 " + path + "commit=abc " + path + "date=2026-02-02T00:00:00Z " + path + "channel=rc"

	//nolint:gosec // the arguments are fixed
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-ldflags", flags, "-o", app, "./testdata/app").
		CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}

	//nolint:gosec // the app was built above
	out, err := exec.CommandContext(t.Context(), app).Output()
	if err != nil {
		t.Fatal(err)
	}

	if got, want := strings.TrimSpace(string(out)), "v1.2.0 abc 2026-02-02 rc"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
