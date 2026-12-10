# Contributing to herdr-forge

Thanks for helping. Bug reports, ideas and pull requests are all welcome; for anything larger than a small fix,
please open an issue first so we can agree on the approach.

## Setup

You need Go 1.27 or later, and herdr, `gh` and/or `glab` to try changes in a live tab.

```sh
git clone https://github.com/Ribas160/herdr-forge
cd herdr-forge
go build -o bin/herdr-forge ./cmd/herdr-forge
herdr plugin link "$PWD"     # does not build: run go build again after every change
```

A tab that is already open keeps the old binary until you close it (`q`) and open it again.

## Tests

```sh
go test ./...
go vet ./...
gofmt -l .                                                                     # must print nothing
docker run --rm -v "$PWD":/src:ro -w /src golang:1.27 go test -count=1 ./...   # Linux
GOOS=windows GOARCH=amd64 go vet ./...                                         # Windows
```

Every change comes with tests: table tests where inputs vary, golden files for anything drawn. After an intended UI
change, rewrite the goldens with `go test ./internal/ui -run Golden -update` and review their diff. No test may talk
to a real GitHub, GitLab or herdr; fake the runner instead. CI runs the suite on Linux, macOS and Windows.

## Style

[CLAUDE.md](CLAUDE.md) describes the architecture and the conventions; the short version:

- `gofmt`; small single-purpose functions; multiline `if` with braces and a blank line before it.
- No comments unless they explain a non-obvious why.
- Ask in an issue before adding a dependency.
- Screen texts, layout and colours are documented in `docs/design/states.md`; keep it, `help.go`, the footer hints
  and the README's key list in sync.

## Made-up data only

This is a public repo. Test fixtures, golden files, docs and examples use made-up data only: hosts
`gitlab.example.com`, `github.com` / `github.example.com`, users `alice`, `bob` and `carol`, projects `acme/*`,
ticket keys like `SHOP-123`. Never commit real responses from your own GitLab or GitHub: recorded responses are
scrubbed first (see `internal/gitlab/testdata/README.md` and `internal/github/testdata/README.md`).

## Commits and pull requests

- [Conventional Commits](https://www.conventionalcommits.org): `feat: add label filter`, `fix: keep selection on
  refresh`; subject at most 72 characters, imperative, no trailing period.
- Add user-visible changes under `## [Unreleased]` in [CHANGELOG.md](CHANGELOG.md).
- Keep pull requests focused: one change, with its tests and docs.
