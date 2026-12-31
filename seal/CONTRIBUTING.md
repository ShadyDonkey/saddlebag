# Contributing to `seal`

This is an extension of the [main contributing guide](../CONTRIBUTING.md).

## The rules

Apps store sealed values, so a mistake here can lock them out of their own data permanently.

- Never change, reuse, or remove an algorithm's number. Only add new ones to the end.
- Never edit or replace a stored sample in `box_test.go`.
- A change to a cipher, to how keys are made, or to the layout of a sealed value needs a new number.

## Changing Open

Run its fuzz test as well as the usual checks:

```sh
go test -run '^$' -fuzz FuzzOpen -fuzztime 30s
```

## Adding an algorithm

1. Put its cipher in its own file, as `aes.go` does. It must make its own random nonce.
2. Add its entry in `algorithms` to `algorithm.go`, `iota` will assign it's number.
3. Add its number to `TestAlgorithmNumbers`.
4. Make a sample with and without a salt, using a separate implementation, as `testdata/generate-outputs.mjs` does. Add
   both to `box_test.go`.
