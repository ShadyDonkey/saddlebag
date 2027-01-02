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

| Part       | Example                            | Purpose                                                                            |
|------------|------------------------------------|------------------------------------------------------------------------------------|
| Prefix     | `myapp`                            | Shows which app the key is for and makes leaked keys easier to spot.               |
| ID         | `FQLArQCw`                         | A non-secret ID that can be safely stored to quickly identify a key.               |
| Secret     | `Ni8610e2FDaSVsSfjmZVUIsLyLa1m2EX` | Random characters.                                                                 |
| Check code | `0IySPp`                           | Catches typos before the lookup. Uses CRC32, or HMAC when [signed](#signing-keys). |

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

`apikey.WithSigningSecrets` and `apikey.WithMixedKeys` are covered in [Signing keys](#signing-keys).

## Signing keys

Anyone can make up a key with a correct check code, and each one costs you a lookup. Sign your keys and only your app
can make the check code, so made-up keys are rejected before the lookup. Signed keys have the same length and layout.

```go
package main

func main() {
	keys, err := apikey.New("myapp", apikey.WithSigningSecrets([]string{newSecret, oldSecret}))
}
```

Secrets must be random and at least 32 bytes. You can make one with `openssl rand -base64 32`.

Signing doesn't replace your lookup or a rate limit. Real and removed keys still reach the lookup every time.

### Replacing a secret

1. Add the new secret to the front of the list. It signs new keys, and keys signed with the old one still work.
2. Replace every key signed with the old secret. Your users hold the keys, so your app can't sign them again.
3. Remove the old secret. Any key still signed with it stops working.

### Signing an app that already has keys

Unsigned keys are rejected once you turn on signing. Add `apikey.WithMixedKeys` to accept both while you replace them:

```go
package main

func main() {
	keys, err := apikey.New("myapp", apikey.WithSigningSecrets(secrets), apikey.WithMixedKeys())
}
```

Remove it once the old keys are replaced. Until then the check code isn't checked, so made-up and mistyped keys reach
your lookup.

This also helps if you lose a secret, as it lets the keys signed with it work while you replace them.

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

| Error                  | Reason                                                                                         |
|------------------------|------------------------------------------------------------------------------------------------|
| `apikey.ErrInvalidKey` | The key is missing, mistyped, a different kind, not signed by you, or your lookup rejected it. |

Any other error from `apikey.Check` came from your lookup.
