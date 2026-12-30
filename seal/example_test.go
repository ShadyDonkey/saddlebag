package seal_test

import (
	"fmt"

	"github.com/ShadyDonkey/saddlebag/seal"
)

func Example() {
	keys := []string{"super-secret-key-do-not-use-in-an-app"}

	box, err := seal.New(seal.AES256GCM, "myapp/oauth-tokens", keys)
	if err != nil {
		panic(err)
	}

	sealed := box.Seal([]byte("secret token"), "users.access_token:42")

	token, err := box.Open(sealed, "users.access_token:42")
	fmt.Println(string(token), err)

	_, err = box.Open(sealed, "users.access_token:43")
	fmt.Println(err)

	// Output:
	// secret token <nil>
	// seal: failed to open value
}
