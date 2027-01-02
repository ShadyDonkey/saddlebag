# Contributing to `apikey`

This is an extension of the [main contributing guide](../CONTRIBUTING.md).

## The rules

People keep their keys for years and apps only store the hash, so a mistake here can stop every existing key from
working permanently.

- Never change the alphabet, the order of a key's parts, or how a key is hashed.
- Never change how either check code is made. Unsigned keys use CRC32. Signed keys use HMAC, with a key made from the
  app's secret and `signingPurpose`.
- Never raise a minimum length or lower a maximum length. Changing a default is fine, it only affects new keys.
- Never edit or replace the stored samples in `keys_test.go` and `signing_test.go`. Only add new ones.

## Changing Hash

With the same options, it must accept every key that an older version made. Run these tests as well as the usual checks:

```sh
go test -run 'SampleIsRecognized|TestChangedLengthsKeepOldKeys|TestSignedKeys' -v
```

With signing on, it must reject unsigned keys unless the app uses `WithMixedKeys`. Otherwise, signing stops nothing.

## Adding a key format

Signed and unsigned keys share one format. Only their check codes differ, so about 1 key in 57 billion matches both by
chance. That's harmless, because the lookup still decides who gets in.

1. Keep the current format working. `Hash` must accept both, and only `Create` should move to the new one.
2. Make sure a key can't be valid in both formats.
3. Make a signed and an unsigned sample using a separate implementation, not `Create`. Add them next to the current
   ones.
