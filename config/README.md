# `saddlebag/config`

Loading and checking your app's settings from a TOML file, with support for environment variables.

```shell
go get github.com/ShadyDonkey/saddlebag/config
```

## Example usage

```toml
token = "${APP_TOKEN}"

[web]
host = "localhost"
```

```go
package main

type Config struct {
	Token config.Secret `toml:"token"`
	Web   Web           `toml:"web"`
}

type Web struct {
	Host string `toml:"host"`
	Port int    `toml:"port" config:"default=8080"`
}

func main() {
	var cfg Config
	if err := config.Load("config.toml", &cfg); err != nil {
		log.Fatal(err)
	}

	web.Start(cfg.Web.Host, cfg.Web.Port)
}
```

If anything is wrong, you get every problem at once:

```text
config: config.toml: 3 problems:
line 1: token: required, but ${APP_TOKEN} is not set
line 5: web.port: not a whole number
web.host: required
```

Misspelled settings are reported too, and values from the file are never shown.

## Required and optional settings

Everything is required unless you say otherwise:

```go
package main

type Config struct {
	Name  string `toml:"name"`                       // required
	Port  int    `toml:"port" config:"default=8080"` // 8080 if it's missing
	Title string `toml:"title" config:"optional"`    // empty if it's missing
	Proxy *Proxy `toml:"proxy" config:"optional"`    // nil if it's missing
	Ready bool   `toml:"-"`                          // not a setting
}
```

A setting is also missing if its text is empty or its environment variable isn't set.

A tag can only hold a single value. For anything else, such as a list, set the default in code before loading:

```go
package main

func main() {
	cfg := Config{
		Hosts: []string{"localhost"}, // used if the file has no hosts
	}

	err := config.Load("config.toml", &cfg)
}
```

## Environment variables

Use `${NAME}` anywhere in text, or `$${` for a real `${`. To use one for a number or a `bool`, make the field a
`config.Env`:

```toml
port = "${PORT}"
```

```go
package main

type Config struct {
	Port config.Env[int] `toml:"port"`
}
```

## Types

Most Go types work as they are. These add something extra, and you read them with `Get()`:

| Type              | In the file             | Use                                               |
|-------------------|-------------------------|---------------------------------------------------|
| `config.Env[int]` | `8080` or `"${PORT}"`   | A number or `bool` that can come from a variable. |
| `config.Secret`   | `"${TOKEN}"`            | Shows `[redacted]` when it's printed or logged.   |
| `config.Secrets`  | `["${NEW}", "${OLD}"]`  | A list of secrets, such as encryption keys.       |
| `config.Duration` | `"1h30m"`               | A length of time.                                 |
| `config.ByteSize` | `"1.5GB"` or `"512KiB"` | A size in bytes.                                  |

## Your own checks

Add a `Validate` method to any section:

```go
package main

func (w Web) Validate() error {
	return config.Join(
		config.Check(w.Port <= 65535, "port", "must be 65535 or less"),
		config.Check(w.Cert == "" || w.Key != "", "key", "required when cert is set"),
	)
}
```

Your messages are shown as they are, so don't put secrets in them.

| Helper            | Use                                                 |
|-------------------|-----------------------------------------------------|
| `config.Join`     | Reports several problems at once.                   |
| `config.Check`    | Reports a problem if the condition is false.        |
| `config.Required` | Reports a problem if the value is empty.            |
| `config.Field`    | Adds a setting's name to an error you already have. |

## Structs from other packages

If you can't add tags to a struct, mark it as `external`. Nothing in it is required, so check what you need yourself:

```go
package main

type Config struct {
	Cache cache.Config `toml:"cache" config:"external"`
}

func (c Config) Validate() error {
	return config.Required("cache.host", c.Cache.Host)
}
```

## Loading without a `.toml` file

Use `config.LoadTOML` if your file has a different extension, or `config.ParseTOML` if you already have the text, such
as in a test.

## Options

| Option                         | Use                                                                          |
|--------------------------------|------------------------------------------------------------------------------|
| `config.WithDefaultsIfMissing` | Uses your defaults if the file doesn't exist, instead of returning an error. |
| `config.WithValidator`         | Runs an extra check, such as one that only one command needs.                |
