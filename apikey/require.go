package apikey

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

type (
	// Lookup resolves a Caller from an API key hash. Return ErrInvalidKey if the key is unknown, expired, or removed.
	Lookup[Caller any] func(ctx context.Context, hash []byte) (Caller, error)

	callerKey[Caller any] struct{}
)

// Check validates the Bearer key in the request's Authorization header and returns its caller.
// It hashes the key with keys and passes the hash and request context to lookup.
// It returns ErrInvalidKey for a missing or invalid scheme or key, or any lookup error.
func Check[Caller any](r *http.Request, keys *Keys, lookup Lookup[Caller]) (Caller, error) {
	var none Caller
	scheme, text, _ := strings.Cut(r.Header.Get("Authorization"), " ")

	if !strings.EqualFold(scheme, "Bearer") {
		return none, ErrInvalidKey
	}

	hash, err := keys.Hash(strings.TrimSpace(text))
	if err != nil {
		return none, err
	}

	caller, err := lookup(r.Context(), hash)
	if err != nil {
		return none, err
	}

	return caller, nil
}

// Require returns HTTP middleware that requires a valid Bearer API key.
// It hashes the key with keys, resolves the caller with lookup, and stores it in the request context.
// Failed checks are rejected using the error handler configured by opts.
func Require[Caller any](keys *Keys, lookup Lookup[Caller], opts ...RequireOption) func(http.Handler) http.Handler {
	o := requireOptions{
		onError: answerError,
	}

	for _, opt := range opts {
		opt(&o)
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				caller, err := Check(r, keys, lookup)
				if err != nil {
					o.onError(w, r, err)

					return
				}

				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), callerKey[Caller]{}, caller)))
			},
		)
	}
}

// From retrieves a Caller value from the given context.
// It returns the value and true if found, otherwise the zero value and false.
func From[Caller any](ctx context.Context) (Caller, bool) {
	caller, ok := ctx.Value(callerKey[Caller]{}).(Caller)

	return caller, ok
}

func answerError(w http.ResponseWriter, _ *http.Request, err error) {
	status := http.StatusInternalServerError

	if errors.Is(err, ErrInvalidKey) {
		w.Header().Set("WWW-Authenticate", "Bearer")

		status = http.StatusUnauthorized
	}

	http.Error(w, http.StatusText(status), status)
}
