package apikey

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type caller struct {
	name string
}

func send(handler http.Handler, authorization string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	r.Header.Set("Authorization", authorization)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)

	return w
}

func TestRequire(t *testing.T) {
	keys := mustNew(t, "myapp")
	good, removed, broken := keys.Create(), keys.Create(), keys.Create()

	lookup := func(_ context.Context, hash []byte) (caller, error) {
		switch {
		case bytes.Equal(hash, good.Hash):
			return caller{name: "matt"}, nil
		case bytes.Equal(hash, broken.Hash):
			return caller{}, errors.New("database is down")
		default:
			return caller{}, ErrInvalidKey
		}
	}

	handler := http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			c, ok := From[caller](r.Context())
			if !ok {
				t.Error("no caller")
			}

			_, _ = w.Write([]byte(c.name))
		},
	)

	for name, test := range map[string]struct {
		authorization string
		status        int
		body          string
	}{
		"good key":        {"Bearer " + good.Text, http.StatusOK, "matt"},
		"lowercase":       {"bearer " + good.Text, http.StatusOK, "matt"},
		"removed key":     {"Bearer " + removed.Text, http.StatusUnauthorized, "Unauthorized\n"},
		"no key":          {"", http.StatusUnauthorized, "Unauthorized\n"},
		"other scheme":    {"Basic " + good.Text, http.StatusUnauthorized, "Unauthorized\n"},
		"database down":   {"Bearer " + broken.Text, http.StatusInternalServerError, "Internal Server Error\n"},
		"no scheme given": {good.Text, http.StatusUnauthorized, "Unauthorized\n"},
	} {
		w := send(Require(keys, lookup)(handler), test.authorization)
		if w.Code != test.status || w.Body.String() != test.body {
			t.Errorf("%s: got %d %q", name, w.Code, w.Body)
		}

		if got := w.Header().Get("WWW-Authenticate"); (got == "Bearer") != (test.status == http.StatusUnauthorized) {
			t.Errorf("%s: WWW-Authenticate is %q", name, got)
		}
	}
}

func TestMistypedKeySkipsLookup(t *testing.T) {
	lookup := func(context.Context, []byte) (caller, error) {
		t.Error("lookup was called")

		return caller{}, nil
	}

	send(Require(mustNew(t, "pipmill"), lookup)(http.NotFoundHandler()), "Bearer "+sample+"x")
}

func TestErrorHandler(t *testing.T) {
	down := errors.New("database is down")
	keys := mustNew(t, "myapp")

	lookup := func(context.Context, []byte) (caller, error) {
		return caller{}, down
	}

	var got error

	onError := WithErrorHandler(
		func(w http.ResponseWriter, _ *http.Request, err error) {
			got = err

			w.WriteHeader(http.StatusServiceUnavailable)
		},
	)

	w := send(Require(keys, lookup, onError)(http.NotFoundHandler()), "Bearer "+keys.Create().Text)
	if w.Code != http.StatusServiceUnavailable || !errors.Is(got, down) {
		t.Errorf("got %d, %v", w.Code, got)
	}
}

func TestFromWithoutRequire(t *testing.T) {
	if _, ok := From[caller](t.Context()); ok {
		t.Error("found a caller")
	}
}
