package self

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLatest(t *testing.T) {
	for name, test := range map[string]struct {
		status  int
		body    string
		want    Update
		problem string
	}{
		"release": {
			status: http.StatusOK,
			body:   `{"tag_name":"v1.2.0","html_url":"https://example.com/v1.2.0","draft":false}`,
			want:   Update{Version: "v1.2.0", URL: "https://example.com/v1.2.0"},
		},
		"tag without v": {
			status: http.StatusOK,
			body:   `{"tag_name":"1.2.0"}`,
			want:   Update{Version: "v1.2.0"},
		},
		"other tag":   {status: http.StatusOK, body: `{"tag_name":"nightly"}`, problem: "nightly"},
		"broken body": {status: http.StatusOK, body: `{`, problem: "failed to read"},
		"no release":  {status: http.StatusNotFound, body: `{}`, problem: "no full release"},
		"rate limit":  {status: http.StatusForbidden, body: `{}`, problem: "403"},
	} {
		server := httptest.NewServer(
			http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path != "/repos/ShadyDonkey/myapp/releases/latest" {
						t.Errorf("%s: asked for %s", name, r.URL.Path)
					}

					w.WriteHeader(test.status)
					_, _ = w.Write([]byte(test.body))
				},
			),
		)

		got, err := latest(t.Context(), server.URL, "ShadyDonkey/myapp")
		if got != test.want || (err != nil) != (test.problem != "") {
			t.Errorf("%s: got %v, %v", name, got, err)
		}

		if err != nil && !strings.Contains(err.Error(), test.problem) {
			t.Errorf("%s: %q doesn't mention %q", name, err, test.problem)
		}

		server.Close()
	}

	for _, repo := range []string{"", "myapp", "/myapp", "ShadyDonkey/", "ShadyDonkey/myapp/releases"} {
		if _, err := Latest(t.Context(), repo); err == nil {
			t.Errorf("repo %q: no error", repo)
		}
	}
}

func TestNewerThan(t *testing.T) {
	update := Update{Version: "v1.10.0"}

	for version, want := range map[string]bool{
		"v1.9.0":                               true,
		"1.9.0":                                true,
		"v1.10.0-rc.1":                         true,
		"v1.9.1-0.20261231120000-abcdefabcdef": true,
		"v1.10.0":                              false,
		"1.10.0":                               false,
		"v1.10.0+dirty":                        false,
		"v1.11.0":                              false,
		"dev":                                  false,
		"":                                     false,
	} {
		if got := update.NewerThan(version); got != want {
			t.Errorf("%q: got %t, want %t", version, got, want)
		}
	}
}
