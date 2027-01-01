package apikey_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/ShadyDonkey/saddlebag/apikey"
)

type Caller struct {
	Project string
}

func Example() {
	keys, err := apikey.New("myapp")
	if err != nil {
		panic(err)
	}

	key := keys.Create()
	callers := map[string]Caller{
		string(key.Hash): {
			Project: "website",
		},
	}

	lookup := func(_ context.Context, hash []byte) (Caller, error) {
		caller, ok := callers[string(hash)]
		if !ok {
			return Caller{}, apikey.ErrInvalidKey
		}

		return caller, nil
	}

	handler := func(w http.ResponseWriter, r *http.Request) {
		caller, _ := apikey.From[Caller](r.Context())
		_, _ = fmt.Fprint(w, "hello ", caller.Project)
	}

	api := apikey.Require(keys, lookup)(http.HandlerFunc(handler))

	for _, text := range []string{key.Text, "wrong"} {
		r := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		r.Header.Set("Authorization", "Bearer "+text)

		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		fmt.Println(w.Code, w.Body)
	}

	// Output:
	// 200 hello website
	// 401 Unauthorized
}
