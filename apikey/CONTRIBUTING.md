# Contributing to `apikey`

This is an extension of the [main contributing guide](../CONTRIBUTING.md).

## The rules

People keep their keys for years and apps only store the hash, so a mistake here can stop every existing key from
working permanently.

- Never change the alphabet, the check code, the order of a key's parts, or how a key is hashed.
- Never raise a minimum length or lower a maximum length. Changing a default is fine, it only affects new keys.
- Never edit or replace the stored sample in `keys_test.go`. Only add new ones.

## Changing Hash

It must accept every key that an older version made. Run these tests as well as the usual checks:

```sh
go test -run 'TestSampleIsRecognized|TestChangedLengthsKeepOldKeys' -v
```

## Adding a key format

1. Keep the current format working. `Hash` must accept both, and only `Create` should move to the new one.
2. Make sure a key can't be valid in both formats.
3. Make a sample using a separate implementation, not `Create`. Add it to `keys_test.go` next to the current one.
