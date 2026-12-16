# internal/github test data

## list_mixed.json, detail_*.json, changes_mixed.json

Hand-written responses for edge cases the real account did not produce on demand (null nodes, team and
re-requested reviewers, outdated threads, pending and empty reviews, status contexts, queued and running
checks, one finished workflow run, truncated lists). Each file maps a GraphQL operation name (`Me`, `ListOpen`,
`ListMerged`, `ListClosed`, `TabCounts`, `Detail`, `ViewerOrgs`, `SearchRepos`, `SearchUsers`) to a response
envelope `{"data": …, "errors": ["…"]}`; `errors` turns the fake runner's answer into a `forge.PartialError`. REST
answers (a PR's files) sit under `"GET <endpoint>"`, e.g. `"GET repos/acme/shop/pulls/409/files?per_page=100&page=1"`,
with the JSON array as `data`; `changes_mixed.json` covers modified, renamed, binary, too large (no patch), removed,
added and unknown-status files.

## recorded/

Real responses of every query the provider builds (`Me`, the three list documents with and without repos,
`TabCounts`, a missing user and a missing repo, `Detail` with and without checks, repo search blank, by text
and by owner, `ViewerOrgs`, user search), recorded read-only from github.com through `github.NewRunner` and
saved in the same envelope. `recorded_test.go` parses them through `Provider`.

They are scrubbed before saving: the viewer becomes `alice` ("Alice Example"), other logins `bob`, `carol`, …
(then `user-N`), people's names `Person N`; owners `acme`, `globex`, …; repo names `shop`, `billing`, … (then
`repo-N`); PR numbers are renumbered from 101 and URLs rewritten to match; comment, review, run and job ids
are renumbered from 9001; titles, bodies, branch names (except `main`, `master`, `staging`, `develop`), file
paths, SHAs, label, workflow, job and status names are replaced; URLs outside github.com become
`https://ci.example.com/job/N`. Structure, field presence, nulls, enum values, counts, line numbers and
timestamps are real. Search results keep their first 6 nodes (the real `issueCount` stays, so lists are
capped) and the detail keeps the first 6 PR comments.

The list recordings (`list_viewer.json`, `list_repos.json`) predate `createdAt` in `PRFields`, so their items
parse with a zero `CreatedAt`; the detail recordings already carry it. Re-record them to cover it.

Before saving, check that no original login, owner, repo, title, branch, path or name survives and grep for
the account's real login. Raw recordings never enter the repo.

`recorded/changes_renamed.json`, `changes_image.json` and `changes_large.json` are first pages of
`pulls/<n>/files` of three public PRs (added, modified and renamed files; a modified PNG without a patch; a
8434-line lock file GitHub sent no patch for), scrubbed like the MR diffs in `internal/gitlab/testdata/README.md`:
made-up paths and SHAs, URLs rewritten to `acme/shop`, every patch line reduced to its prefix, indentation and
`made-up line N`, PRs renumbered 101–103. Statuses, counts, hunk headers and which fields are missing are real.

## gh/

Real `gh` 2.106.1 output used by the runner classification tests in `runner_test.go`:

- `not_logged_in.stderr`: no credentials (an empty `GH_CONFIG_DIR`), exit 4
- `bad_credentials.stdout`, `bad_credentials.stderr`: an invalid `GH_TOKEN`, HTTP 401
- `dns.stderr`: host `nonexistent.invalid`
- `graphql_error.stdout`, `graphql_error.stderr`: an unknown field (errors only, exit 1)
- `partial.stdout`, `partial.stderr`: data plus a NOT_FOUND error, exit 1 (login scrubbed to `alice`)
- `http_502.stderr`: GitHub timing out on a heavy search (stdout is not JSON)

## golden/

`query_*.graphql` hold the generated list, tab-count, detail, repo, organization and user documents;
`parsed_*.json` hold the `forge` values parsed from `recorded/`. Rewrite both with
`go test ./internal/github -update`.

## schema/

`__type` dumps from the github.com GraphQL schema, one file per type, used by `schema_test.go`: it fails when
an enum value has no explicit mapping in `mapping.go`, or a field or argument the documents use is missing or
deprecated. Each file keeps names, kinds and type references only (descriptions only for enum values):

```sh
jq -n --arg n MergeStateStatus '{query: "query($n: String!) { __type(name: $n) { name kind fields(includeDeprecated: true) { name isDeprecated args { name type { ...T } } type { ...T } } enumValues(includeDeprecated: true) { name description isDeprecated } interfaces { name } possibleTypes { name } } } fragment T on __Type { kind name ofType { kind name ofType { kind name ofType { kind name ofType { kind name } } } } }", variables: {n: $n}}' \
  | gh api graphql --hostname github.com --input - \
  | jq -f extract.jq > schema/MergeStateStatus.json
```

`extract.jq` is the one in `internal/gitlab/testdata/README.md` with `.__schema.types[] | select(.name == $name)`
replaced by `.data.__type`.
