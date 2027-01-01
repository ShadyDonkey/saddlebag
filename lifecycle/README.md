# `saddlebag/lifecycle`

Starting your app's parts in order, stopping them in reverse, and handling stop signals.

```shell
go get github.com/ShadyDonkey/saddlebag/lifecycle
```

## Example usage

```go
package main

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	app := lifecycle.New()
	defer app.CleanupIfNotRun()

	db, err := openDB()
	if err != nil {
		return err
	}
	app.OnStop("database", db.Close)

	app.Service("bot", bot.Open, bot.Close)
	app.Group(
		"servers",
		lifecycle.Go("web", web.Run),
		lifecycle.Go("api", api.Run),
	)

	return app.Run(context.Background())
}
```

When the app is told to stop, both servers stop together, then the bot, and the database closes last. Each step waits
for the one before it.

## Adding parts

Add parts in the order they're needed.

| Method        | Use                                               | Example         |
|---------------|---------------------------------------------------|-----------------|
| `app.Go`      | Something that runs until its context ends.       | Web server      |
| `app.Service` | Something with separate start and stop functions. | Bot, job queue  |
| `app.OnStop`  | Something already open that needs to be closed.   | Database        |
| `app.Group`   | Parts that can stop at the same time.             | Several servers |

Start and stop functions can take a context or not, and return an error or not. Use whatever you already have.

If a start function can be slow, use one that takes a context. Otherwise the app can't stop until it returns.

Only add parts that last as long as your app does. If one of them ends by itself, the whole app stops. Anything that
runs once should be a normal function call before `app.Run`.

### Web servers

`app.Go` needs a function that stops when its context ends. For `net/http` that looks like this:

```go
package main

func runWeb(ctx context.Context) error {
	server := &http.Server{Addr: ":8080", Handler: handler}
	failed := make(chan error, 1)

	go func() { failed <- server.ListenAndServe() }()

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
		return server.Shutdown(context.WithoutCancel(ctx)) // waits for current requests
	}
}
```

## Stopping

The app stops on an interrupt (`Ctrl+C`), a `SIGTERM`, or when the context you gave `app.Run` ends. It also stops when
something goes wrong:

| What happens                       | Result                                                               |
|------------------------------------|----------------------------------------------------------------------|
| A part fails to start              | Later parts never start and the ones that did are stopped.           |
| A part fails or panics             | Everything stops in the usual order and `app.Run` returns the error. |
| A part ends early without an error | Everything stops and `app.Run` returns an error that names the part. |
| A part won't stop                  | It's left behind after its time limit and the rest still stop.       |
| A second signal arrives            | The app ends immediately.                                            |

Panics are only caught in the functions you add, not in goroutines they start.

### Returning early

Always defer `app.CleanupIfNotRun`. If something fails and you return before `app.Run`, it closes everything you added
with `app.OnStop`. After `app.Run` it does nothing.

## Options

| Option                       | Use                                                             | Default   |
|------------------------------|-----------------------------------------------------------------|-----------|
| `lifecycle.WithStopTimeout`  | Limits how long each part has to stop.                          | 5 seconds |
| `lifecycle.WithTotalTimeout` | Limits how long everything has to stop.                         | No limit  |
| `lifecycle.WithLogger`       | Logs starts and stops as debug messages and problems as errors. | No logs   |

`WithStopTimeout` works on `lifecycle.New` for every part, or on a single part. `0` uses the default and
`lifecycle.NoLimit` turns the limit off.

If the total limit runs out, any parts still waiting for their turn aren't stopped. Docker kills an app after 10 seconds
by default and Kubernetes after 30, so keep your total below that.
