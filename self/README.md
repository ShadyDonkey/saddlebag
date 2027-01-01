# `saddlebag/self`

Reporting an app's own version and other data. Also provides checks for new releases on GitHub.

```shell
go get github.com/ShadyDonkey/saddlebag/self
```

## Example usage

```go
package main

import (
	"context"
	"log/slog"

	"github.com/ShadyDonkey/saddlebag/self"
)

func main() {
	slog.Info("starting", "version", self.Version(), "commit", self.Commit(), "channel", self.Channel())

	latest, _ := self.Latest(context.Background(), "ShadyDonkey/myapp")

	if latest.NewerThan(self.Version()) {
		slog.Info("a newer version is available", "version", latest.Version, "url", latest.URL)
	}
}
```

## Version details

| Function         | Returns                             | If it's unknown |
|------------------|-------------------------------------|-----------------|
| `self.Version()` | Version, always starting with a `v` | `dev`           |
| `self.Commit()`  | Git commit                          | Empty text      |
| `self.Date()`    | Build flag's date, or the commit's  | A zero time     |
| `self.Channel()` | [Release channel](#channels)        | `dev`           |

Go records these when it builds an app inside its Git folder, build flags replace what Go recorded.

### Build flags

Set these if your builds don't have the Git folder, which is common in Docker. All of them are optional. For
[GoReleaser](https://goreleaser.com):

```yaml
ldflags:
  - -X github.com/ShadyDonkey/saddlebag/self.version={{.Version}}
  - -X github.com/ShadyDonkey/saddlebag/self.commit={{.Commit}}
  - -X github.com/ShadyDonkey/saddlebag/self.date={{.CommitDate}}
  - -X github.com/ShadyDonkey/saddlebag/self.channel={{ if .IsSnapshot }}dev{{ end }}
```

Go ignores a misspelled path without a warning, so check the version in your release build. The date must look like
`2026-12-31T12:00:00Z` (RFC 3339).

An empty channel is worked out from the version if possible.

### Channels

If the build flags don't set a channel, or set one that isn't in this table, it's worked out from the version:

| Channel           | Value         | Versions                                                        |
|-------------------|---------------|-----------------------------------------------------------------|
| `self.Release`    | `release`     | `v1.2.0`                                                        |
| `self.RC`         | `rc`          | `v1.2.0-rc.1`, `v1.2.0-rc1`                                     |
| `self.PreRelease` | `pre-release` | `v1.2.0-beta`, `v1.2.0-alpha.1`, or any other pre-release       |
| `self.Nightly`    | `nightly`     | `v1.3.0-nightly.20261231`                                       |
| `self.Dev`        | `dev`         | `dev`, any other text, or a build with changes made after a tag |

If your nightly builds don't have a version like that, set the channel flag to `nightly` manually.

## Checking for updates

`Latest` only looks at full releases in public repos, and only when you call it. It gives up after 10 seconds.

`NewerThan` is always false for a `dev` version, because there is nothing to compare. A build made after a tag does have
a version, so it can still find a newer release.
