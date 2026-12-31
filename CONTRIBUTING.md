# Contributing

## AI usage and when it's allowed

### Issues

While we don't discourage AI assistance throughout the process, if your actual issue is AI generated it will be
evaluated with bias and may be outright ignored. AI is a tool to assist developers, not create slop.

### Pull requests

If you used AI at all, say how in the PR. This is just so we know which models are being used and how they're being
used.

If the PR is entirely AI generated you **MUST** include all info such as the harness, models, and any other relevant
info in the PR. AI generated PRs can be closed with prejudice at any point, we do not have to provide a reason.

## What belongs here

- Code that multiple apps need.
- Small-ish packages built on Go's standard library or an established one.
- Utility packages that will assist others.

## Checks

Various workflows in `.github/workflows` run on every PR. GoLand should handle most of this for you, but you can run it
yourself. Each package is its own Go module, so run these in the folder of the package you changed:

```sh
cd seal
go mod tidy
golangci-lint fmt
golangci-lint run
go vet ./...
go test -race ./...
```

Some packages have extra rules. Check for a `CONTRIBUTING.md` in the package's folder, such as
[`seal/CONTRIBUTING.md`](seal/CONTRIBUTING.md), before you change it.

## Branches

Only one long-lived branch exists, that's the `main` branch. All releases are tagged off this branch and every PR
targets it. Only complete features or fixes should be merged to `main`.

Ideally any work will happen in `fix/` or `feat/` branches.

## Commits and PRs

PRs are squash merged and the PR title becomes the commit message. We have a workflow that validates the title against
[Conventional Commits](https://www.conventionalcommits.org/), and it needs to pass before we merge.

Put the package name in the title, such as `fix(seal): …`. Release notes and version bumps are generated from these
titles, so vague titles are discouraged. Use `!` for breaking changes, such as `feat(seal)!: …`.

Keep PRs focused on one change to one package. A bug fix and an unrelated refactor should be two PRs. If required, we
can use [Stacked
PRs](https://docs.github.com/en/pull-requests/how-tos/create-pull-requests/creating-stacked-pull-requests).

## Adding a package

1. Create its folder and run `go mod init github.com/ShadyDonkey/saddlebag/<name>` in it. Don't add a `go.mod` at the
   top of the repo.
2. Add its name to `package` in `.github/workflows/ci.yaml`.
3. Add its name to `packages` in `release-please-config.json`.
4. If it has dependencies, copy a `gomod` entry in `.github/dependabot.yaml` and change the folder and group name.
5. Add its name to `scopes` in `.github/workflows/valid-pr.yaml`.
6. Add it to the table in `README.md`.
7. If it has rules of its own, add a `CONTRIBUTING.md` to its folder.

## Releasing

Releases are automated, so you don't need to do anything for them. Merges to `main` feed release-please, which keeps a
release PR open for each package that has changes to release, with its changelog and version bump. Merging that PR
publishes the version.

Each package has its own version and stays on v0.x until we decide it's stable. Until then, a fix raises the last number
and a feature or breaking change raises the middle one. Other types, such as `chore` and `docs`, don't cause a release.

Don't edit a `CHANGELOG.md` or `.release-please-manifest.json` by hand.

To move a package to v1, a maintainer merges a PR that changes a file in its folder, with `Release-As: 1.0.0` as the
last line of the squash commit message.

## Reporting bugs

Open an issue with:

- What you expected and what happened instead
- The package, its version, and your Go version
- The smallest piece of code that shows the problem
- Any error message, with keys, tokens and other secrets removed

## Security

If you've found a vulnerability, don't open a public issue. [Report it privately on
GitHub](https://github.com/ShadyDonkey/saddlebag/security/advisories/new), and we'll work out a fix and disclosure with
you.

## License

Saddlebag is licensed under [MIT](LICENSE). By contributing via PRs, issues, or in any other manner you agree that your
contributions will be released under the same license.
