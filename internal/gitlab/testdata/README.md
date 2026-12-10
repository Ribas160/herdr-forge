# internal/gitlab test data

## list_*.json, detail_*.json, repos_*.json, users_*.json, me.json

Hand-written responses for edge cases the real instance did not produce on demand (partial errors,
null nodes, removed-line comments, truncated discussions, every enum value). Each file maps a GraphQL
operation name (`Me`, `ListOpened`, `ListMerged`, `ListClosed`, `TabCounts`, `Detail`,
`SearchRepos`, `SearchUsers`) to a response envelope `{"data": …, "errors": ["…"]}`; `errors` turns the fake
runner's answer into a `forge.PartialError`.

## recorded/

Real responses of every query the provider builds (`Me`, the three list documents, `TabCounts`,
`Detail` with and without a pipeline, repo search with and without text, a missing repo and a
missing user), recorded read-only from a GitLab 19.5.6-ee instance through `gitlab.NewRunner` and
saved in the same envelope. `recorded_test.go` parses them through `Provider`.

They are scrubbed before saving: usernames become `alice`, `bob`, …; project paths `acme/…`
(nesting depth kept); the host `gitlab.example.com`; iids, note, job and pipeline ids are
renumbered; titles, descriptions, labels, note bodies, branch names (except `master`, `main`,
`staging`), file paths, SHAs and stage/job names are replaced. Structure, field presence, nulls,
enum values, counts and timestamps are real. Lists keep the first 6 nodes per connection (the real
`count` stays, so the page is capped) and the detail keeps 9 of its discussions (system, positioned
and plain ones).

## glab/

Real `glab` 1.108 output used by the runner classification tests in `runner_test.go`:

- `not_logged_in.stderr`: no credentials for the host (an empty `GLAB_CONFIG_DIR`)
- `unauthorized.stdout`, `unauthorized.stderr`: invalid token, HTTP 401
- `dns.stderr`: host `nonexistent.invalid`

## golden/

`query_*.graphql` hold the generated list, tab-count, detail, repo-search and user-search documents;
`parsed_*.json` hold the `forge` values parsed from `recorded/`. Rewrite both with
`go test ./internal/gitlab -update`.

## schema/

`__type` dumps from the GitLab 19.5.6-ee GraphQL schema, one file per type. Used by
`schema_test.go`, which fails when an enum value has no explicit mapping in `mapping.go`.

Each file keeps names, kinds and type references only (no descriptions, except for enum values):

- objects: `Query`, `CurrentUser`, `UserCore`, `Project`, `MergeRequest`, `MergeRequestConnection`,
  `MergeRequestReviewer`, `UserMergeRequestInteraction`, `DiffStatsSummary`, `Pipeline`, `CiStage`,
  `CiJob`, `Discussion`, `Note`, `DiffPosition`, `QueryComplexity`
- enums: `DetailedMergeStatus`, `PipelineStatusEnum`, `CiJobStatus`, `MergeRequestState`,
  `MergeRequestReviewState`

GitLab answers every introspection query, including `__type(name:)`, with its cached full
`__schema` result, so the files are cut out of one full dump:

```sh
echo '{"query":"{ __schema { queryType { name } } }"}' \
  | glab api graphql --hostname <host> --header 'Content-Type: application/json' --input - \
  | jq .data > full-schema.json

cat > extract.jq <<'EOF'
def t: if . == null then null elif .kind == "NON_NULL" then (.ofType|t) + "!" elif .kind == "LIST" then "[" + (.ofType|t) + "]" else .name end;
.__schema.types[] | select(.name == $name) |
{
  name, kind,
  fields: (if .fields then [.fields[] | {name, type: (.type|t), args: [.args[] | {name, type: (.type|t)}], deprecated: (.isDeprecated // false)}] else null end),
  enumValues: (if .enumValues then [.enumValues[] | {name, description, deprecated: (.isDeprecated // false)}] else null end),
  interfaces: (if .interfaces then [.interfaces[].name] else null end),
  possibleTypes: (if .possibleTypes then [.possibleTypes[].name] else null end)
} | with_entries(select(.value != null))
EOF

jq --arg name DetailedMergeStatus -f extract.jq full-schema.json > schema/DetailedMergeStatus.json
```

The schema contains no personal data. Responses recorded from real queries must be scrubbed as
described under `recorded/` before they are saved here.
