# Saddlebag

Go utilities we got tired of copy-pasting. Each package is its own Go module with its own version. Needs Go 1.27 or
newer.

| Package                          | Purpose                                                             |
|----------------------------------|---------------------------------------------------------------------|
| [`logging`](./logging/README.md) | Setting up `log/slog` from your app's config                        |
| [`seal`](./seal/README.md)       | Encrypting and decrypting values with built-in key rotation support |
| [`self`](./self/README.md)       | Reporting an app's own version and checking for a newer one         |

Install a package by its full path, example:

```shell
go get github.com/ShadyDonkey/saddlebag/seal
```

## License

[MIT](LICENSE)