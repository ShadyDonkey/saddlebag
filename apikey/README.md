# `saddlebag/apikey`

Creating API keys, validation, typo checks, and HTTP middleware.

```shell
go get github.com/ShadyDonkey/saddlebag/apikey
```

## Example usage

```go
package main

type Caller struct {
	ProjectID int
}

func main() {
	keys, err := apikey.New("myapp")

	// Create a key. Show key.Text to its owner once and store the rest.
	key := keys.Create()
	err = db.SaveKey(ctx, projectID, key.ID, key.Hash)

	// Find who a key belongs to.
	lookup := func(ctx context.Context, hash []byte) (Caller, error) {
		return db.CallerByKeyHash(ctx, hash) // apikey.ErrInvalidKey if it's unknown, expired, or removed
	}

	// Check every request.
	requireKey := apikey.Require(keys, lookup)
	http.Handle("/api/", requireKey(http.HandlerFunc(handler)))
}

func handler(w http.ResponseWriter, r *http.Request) {
	caller, ok := apikey.From[Caller](r.Context())
}
```

Clients send the key in a header:

```text
Authorization: Bearer <key>
```

## Key format

```text
myapp_FQLArQCw_Ni8610e2FDaSVsSfjmZVUIsLyLa1m2EX0IySPp
```

| Part       | Example                            | Purpose                                                              |
|------------|------------------------------------|----------------------------------------------------------------------|
| Prefix     | `myapp`                            | Shows which app the key is for and makes leaked keys easier to spot. |
| ID         | `FQLArQCw`                         | A non-secret ID that can be safely stored to quickly identify a key. |
| Secret     | `Ni8610e2FDaSVsSfjmZVUIsLyLa1m2EX` | Random characters.                                                   |
| Check code | `0IySPp`                           | Uses CRC32 to catch typos before the lookup.                         |

### Prefix

Prefixes can be up to 32 characters using lowercase letters, numbers, and single underscores. They must start with a
letter.

If you have different kinds of keys, call `apikey.New` for each one with its own prefix, such as `myapp_live` and
`myapp_test`. A key from one won't be accepted by the other.

Once you've handed out keys do not change the prefix. Existing keys will stop working.

## Storing keys

Store `key.ID` and `key.Hash`, **never** `key.Text` as that is the unhashed API key you give to your users.

Anything else, such as the owner, permissions, or expiration, is up to your application. Check those in your lookup and
return `apikey.ErrInvalidKey` if the key shouldn't be accepted.

## Options

| Option                    | Use                               | Default | Min | Max |
|---------------------------|-----------------------------------|---------|-----|-----|
| `apikey.WithIDLength`     | Changes the length of the ID.     | 8       | 6   | 64  |
| `apikey.WithSecretLength` | Changes the length of the secret. | 32      | 32  | 256 |

You can change these at any time. They only affect new keys, so existing ones will continue to work.

## Middleware

`apikey.Require` works with `net/http` and any router that uses standard middleware, such as chi.

By default, it responds with a 401 if the key is invalid or a 500 if your lookup fails. You can respond with something
else by using `apikey.WithErrorHandler`:

```go
package main

func main() {
	onError := func(w http.ResponseWriter, r *http.Request, err error) {
		status, body := http.StatusInternalServerError, `{"error":"something went wrong"}`

		if errors.Is(err, apikey.ErrInvalidKey) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			status, body = http.StatusUnauthorized, `{"error":"invalid key"}`
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}

	requireKey := apikey.Require(keys, lookup, apikey.WithErrorHandler(onError))

	http.Handle("/api/", requireKey(http.HandlerFunc(handler)))
}
```

### gin and others

If your router has its own kind of middleware, use `apikey.Check` to write one:

```go
package main

func requireKey(c *gin.Context) {
	caller, err := apikey.Check(c.Request, keys, lookup)

	switch {
	case errors.Is(err, apikey.ErrInvalidKey):
		c.AbortWithStatus(http.StatusUnauthorized)
	case err != nil:
		c.AbortWithStatus(http.StatusInternalServerError)
	default:
		c.Set("caller", caller)
	}
}
```

### Without HTTP

Use `keys.Hash` to validate a key from anywhere else and get the hash to look up. It doesn't mean the key exists or is
valid in your system, only that it looks like one of yours. You will still need to do a lookup and validate the key hash
itself against your records.

## Errors

| Error                  | Reason                                                                      |
|------------------------|-----------------------------------------------------------------------------|
| `apikey.ErrInvalidKey` | The key is missing, mistyped, a different kind, or your lookup rejected it. |

Any other error from `apikey.Check` came from your lookup.
