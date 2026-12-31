# `saddlebag/seal`

Encrypting and decrypting values with built-in key rotation support.

```shell
go get github.com/ShadyDonkey/saddlebag/seal
```

## Example usage

```go
package main

import (
	"fmt"
	"os"

	"github.com/ShadyDonkey/saddlebag/seal"
)

const purpose = "myapp/oauth-tokens"

// Stands in for your database.
var tokens = map[int][]byte{}

func label(userID int) string {
	return fmt.Sprintf("users.access_token:%d", userID)
}

func main() {
	oldKey := os.Getenv("OLD_KEY")
	newKey := os.Getenv("NEW_KEY")

	// Seal a token and store it.
	box, _ := seal.New(seal.AES256GCM, purpose, []string{oldKey})
	tokens[42] = box.Seal([]byte("secret token"), label(42))

	// Read it back.
	token, _ := box.Open(tokens[42], label(42))
	fmt.Println(string(token)) // secret token

	// It won't open as another user's token.
	_, err := box.Open(tokens[42], label(43))
	fmt.Println(err) // seal: failed to open value

	// Replace the key. The first key seals, and every key can open.
	box, _ = seal.New(seal.AES256GCM, purpose, []string{newKey, oldKey})

	for id, sealed := range tokens {
		if output, resealed, _ := box.Reseal(sealed, label(id)); resealed {
			tokens[id] = output
		}
	}
}
```

## Sealing a value

You need a purpose to create a Box, and a label to seal or open a value. Neither is secret, but both must stay the same.
If either one changes, existing values won't open.

### Purpose

When you create a Box it requires a purpose, in most cases it can be a simple description such as `myapp/oauth-tokens`.
This is required because we use it as part of the [HKDF
`info` input](https://datatracker.ietf.org/doc/html/rfc5869#section-3.2) alongside metadata about the algorithm used.
This gives each purpose its own encryption key, so a value sealed for one purpose won't open for another, even if both
use the same application key.

### Label

The label adds swap protection. The sealing process binds the encrypted data to the label, so a different label will not
be able to open the value.

For example: you could bind it to a user ID and if a bad actor swapped the encrypted data from one row to theirs the
application would fail to open the swapped row because the bound label does not match.

## Available Algorithms

| Standard    | Usage            | Overhead |
|-------------|------------------|----------|
| AES-256-GCM | `seal.AES256GCM` | 29 bytes |

A sealed value is as many bytes as the original plus the listed overhead.

## Keys

The application keys must be random and at minimum 32 bytes. You can make one with `openssl` to get started:

```shell
openssl rand -base64 32
```

### Rotating keys

With `saddlebag/seal` you can also replace a key with ease:

1. Add the new key to the front of the list and deploy.

   *Seals will be done with the new key and the old ones can still be opened.*
2. `Reseal` all the currently stored values and store the new output.
3. Once every value is resealed, remove the old key and re-deploy your application.

   *Any value still sealed with the old key won't open after this.*

### Changing algorithms

Works exactly the same as rotating keys conceptually. Update all references, `Reseal` the values, and you're good to go.

## Salt (optional)

To add an extra layer of security, you can leverage `seal.WithSalt` in your Box creation. It is recommended you make
this decision as soon as possible as once data is sealed any changes to the salt (add, remove, modify) will make all
previously sealed values unable to be opened. You **cannot** use `Reseal` to fix this.

```go
box, _ := seal.New(seal.AES256GCM, purpose, keys, seal.WithSalt(salt))
```

## Errors

| Error                   | Reason                                                                  |
|-------------------------|-------------------------------------------------------------------------|
| `seal.ErrOpen`          | The value was changed or the key, salt, purpose, or label is different. |
| `seal.ErrUnknownFormat` | The value is empty or this version doesn't support its algorithm.       |
