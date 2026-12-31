package self

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

const (
	githubAPI       = "https://api.github.com"
	latestTimeout   = 10 * time.Second
	maxResponseSize = 10 << 20
)

// Update is a published release of an app.
type Update struct {
	// Version is the release's tag, such as "v1.2.0".
	Version string
	// URL is the release's page on GitHub.
	URL string
}

// Latest returns the newest full release of a public GitHub repo, such as "ShadyDonkey/myapp". It leaves out
// pre-releases.
func Latest(ctx context.Context, repo string) (Update, error) {
	return latest(ctx, githubAPI, repo)
}

// NewerThan reports whether the update is newer than a version, such as the one from Version. It's false if the version
// can't be compared, such as "dev".
func (u Update) NewerThan(version string) bool {
	version = addV(version)

	return semver.IsValid(version) && semver.Compare(addV(u.Version), version) > 0
}

func latest(ctx context.Context, api, repo string) (Update, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return Update{}, fmt.Errorf("self: invalid repo %q: use owner/name", repo)
	}

	ctx, cancel := context.WithTimeout(ctx, latestTimeout)
	defer cancel()

	address := api + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name) + "/releases/latest"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, http.NoBody)
	if err != nil {
		return Update{}, fmt.Errorf("self: %w", err)
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "shadydonkey-saddlebag-self")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Update{}, fmt.Errorf("self: failed to check for updates: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return Update{}, fmt.Errorf("self: %s has no full release, or isn't a public repo", repo)
	default:
		return Update{}, fmt.Errorf("self: failed to check for updates: GitHub answered %s", resp.Status)
	}

	var release struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}

	if err := json.UnmarshalRead(io.LimitReader(resp.Body, maxResponseSize), &release); err != nil {
		return Update{}, fmt.Errorf("self: failed to read GitHub's answer: %w", err)
	}

	update := Update{Version: addV(release.TagName), URL: release.HTMLURL}

	if !semver.IsValid(update.Version) {
		return Update{}, errors.New("self: the latest release's tag isn't a version: " + release.TagName)
	}

	return update, nil
}
