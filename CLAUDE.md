# herdr-forge

herdr plugin (Go, Bubble Tea v2) that browses GitHub pull requests and GitLab merge requests in a herdr tab, one
driver at a time (`d` switches in place). Read-only: it never writes to either forge. User-facing facts live in
`README.md`; every screen's layout, texts and colours in `docs/design/states.md`.

## Commands

```sh
go build -o bin/herdr-forge ./cmd/herdr-forge   # herdr plugin link does not build; rebuild after every change
go test ./...
go vet ./...
gofmt -l .                                       # must print nothing
go test ./internal/ui -run Golden -update        # rewrite UI goldens after an intended UI change
go test ./internal/gitlab -update                # rewrite generated GraphQL documents and parsed fixtures
go test ./internal/github -update                # same for the GitHub provider
docker run --rm -v "$PWD":/src:ro -w /src golang:1.27 go test -count=1 ./...   # full suite on Linux
GOOS=windows GOARCH=amd64 go vet ./...                                          # Windows cannot run here:
GOOS=windows GOARCH=amd64 go test -c -o "$(mktemp -d)/" ./...                   # vet and compile every test
vhs docs/demo.tape                               # re-record docs/demo.gif and docs/images/*.png (demo mode)
```

Before calling a platform change done, also cross-build `darwin`/`linux`/`windows` × `amd64`/`arm64`
(`GOOS=… GOARCH=… go build -o "$(mktemp -d)/" ./cmd/herdr-forge`).

Review the diff of any rewritten golden file before committing it.

## Install step, CI and releases

- `herdr-plugin.toml` `[[build]]` runs `sh scripts/install.sh` (linux, macos) or `powershell -NoProfile
  -ExecutionPolicy Bypass -File scripts/install.ps1` (windows) on `herdr plugin install`/`update` (not on `link`).
  Both read the top-level `version` of the manifest (the single version source), download
  `herdr-forge-<darwin|linux|windows>-<amd64|arm64>[.exe]` and `checksums.txt` from
  `https://github.com/Ribas160/herdr-forge/releases/download/v<version>/`, verify SHA-256 and install
  `bin/herdr-forge[.exe]`. A missing or wrong checksum is a hard failure; no release, no asset for the platform,
  an unsupported OS/arch or no downloader falls back to `go build` when `go` is on PATH, else one message naming
  what to install. They never write the manifest (herdr aborts the install if the build changes it) and never run
  what they download. `install_script_test.go` runs `install.sh` with a fake `curl`/`wget`/`uname`/`go` on a
  PATH of symlinked tools against a fixture release; `install.ps1` is only parsed (when `pwsh` exists) and run
  for real by CI on Windows.
- Installs from the default branch download the binary of the manifest's version, so a change to the manifest's
  commands that needs a new binary must ship as a release (version bump), never on its own.
- `scripts/build-release.sh [TAG]` builds the six static binaries (`CGO_ENABLED=0 -trimpath -ldflags "-s -w
  -X main.version=<v>"`) into `dist/` (gitignored), writes `checksums.txt` and `release-notes.md` (the CHANGELOG
  section of the version) and fails when `TAG` is not `v<manifest version>` or the section is missing.
  `herdr-forge --version` prints `main.version`; a plain `go build` reports the VCS pseudo-version, else `dev`.
- CI (`.github/workflows/ci.yml`, push and PR): gofmt, `go vet` (also `GOOS=windows`), `go test -race` on
  ubuntu, `go test` on windows, the real build step per OS (falls back to `go build` until the manifest's
  release exists), and the six cross-builds. Only `actions/checkout@v7` and `actions/setup-go@v7` (Go from
  `go.mod`). No macOS runner: GitHub's hosted macOS jobs were often never picked up (15 min timeout), so macOS
  is covered by the darwin cross-builds and by running the suite locally. `.gitattributes` keeps LF on Windows
  checkouts (goldens and fixtures compare bytes).
- Release: (1) bump `version` in `herdr-plugin.toml` and move the `Unreleased` notes of `CHANGELOG.md` to
  `## [<version>] - <date>` (update the compare links); `TestManifestVersionIsReleased` checks the section exists;
  (2) commit `chore: release v<version>`; (3) `git tag v<version>` and push the tag first, wait for
  `.github/workflows/release.yml` (tests, `build-release.sh "$GITHUB_REF_NAME"`, `gh release create --verify-tag`
  with the assets and notes, `GITHUB_TOKEN` with `contents: write`) to go green, then push the default branch, so
  installs from it never see a version without a release.

## Architecture

- `internal/forge` is the provider-neutral core (types, `Provider`, error kinds, `Terms`). `internal/ui` and
  `internal/filter` depend only on it, never on `internal/gitlab`. Provider-specific words and URLs come from the
  provider: `Terms` (`Name`, `Noun`, `RefPrefix`, `Tool`, `PipelineNoun`, …) and `Provider.ListURL`. Capabilities
  that change wording are `Terms` fields too: `ExactApprovals` false (GitHub) makes the UI show
  `forge.ChangeRequest.ReviewDecision()` (`review required` / `changes requested` / `approved`) instead of
  `N of M`, and `MergeBlockers(terms)` words the banner the same way. Never test the provider name in the UI.
- `cmd/herdr-forge` wires everything: flags (`--driver`, `--host`, `--demo`, `--version`, before the subcommand), `run` / `toggle` /
  `open-url`, the hand-off socket around `tea.Program`, and the injectable `environment` (getenv, glab host, UI
  runner, herdr runner) that its tests fake.
- Driver registry: `cmd/herdr-forge/drivers.go` (`driverSpecs`, in `config.Drivers` order = switch order: `github`,
  `gitlab`). A spec has the id, `Terms`, default host and provider constructor. `run` builds a `ui.Driver` per spec
  (host, provider or setup error, its own state and saver) and passes them all; the UI only sees `ui.Driver`s.
- Starting driver: `--driver` > the workspace's remembered driver (`store.Saved.Driver`) > `driver` in the plugin
  config > `github` (`chooseDriver`; unknown values are skipped). The remembered driver is written only on a switch
  (`d` or a link to the other forge), so the config default applies to workspaces that never switched.
- Host per driver: `--host` (only for the starting driver), else `[github]`/`[gitlab] host` in the config, else the
  CLI default: `$GH_HOST` or `github.DefaultHost` for gh (no subprocess), `glab config get host` (5 s timeout) for
  glab. Resolved for both drivers by `run` only; `toggle` and `open-url` never ask a CLI. A missing glab
  (`exec.ErrNotFound`) gets its own setup text. No command in `herdr-plugin.toml` names a host or driver;
  `cmd/herdr-forge/manifest_test.go` enforces that and pins both link handler patterns.
- Plugin config: `internal/config` reads `$HERDR_PLUGIN_CONFIG_DIR/config.toml` (herdr sets it for plugin commands),
  else `<herdr config dir>/plugins/config/herdr-forge/config.toml`, the dir `herdr plugin config-dir herdr-forge`
  prints (verified on herdr 0.9.5: it follows `XDG_CONFIG_HOME`, not `HERDR_CONFIG_PATH`; `config.HerdrDir` is shared
  with `theme`). Keys: `driver`, `images`, `[github] host`, `[gitlab] host`. Missing file = defaults; unreadable,
  invalid TOML, an unknown driver or images value → `ui.Config.SetupErr` (global setup screen, no switch); unknown
  keys → `config:` warnings.
- Provider text is untrusted: `ui.New` wraps the provider in `forge.Clean` (`internal/forge/clean.go`), which runs
  every string and error message through `forge.CleanText` (drops C0 except newline, DEL, C1 and the Kitty image
  placeholder U+10EEEE; tabs become spaces) so MR text cannot inject terminal escape sequences or place images. A
  new string field in a forge type needs a line in its `clean` method; `clean_test.go` fails otherwise. glamour
  decodes character references (`&#x1b;`) after that and emits its own OSC 8 links, so `renderMarkdown` filters its
  output with `keepOnlyStyling`: only text, newlines and SGR (`ESC[…m`) survive; every other escape (OSC incl.
  OSC 8, DCS, APC, non-SGR CSI) and control character is dropped. Any new renderer that decodes markup needs the
  same output filter.
- `Provider.ListURL` returns `""` when the provider has no single page for the query; the UI then explains that in
  the status line instead of opening something wider.

## List sort

- Eight user sorts, `filter.Sort` in `internal/filter/sort.go`, saved per tab as `Filter.Sort` (`omitempty`): one
  value per field and direction, `updated-desc` (default), `updated-asc`, `created-desc`, `created-asc`, `repo-az`,
  `repo-za`, `status-blocked`, `status-ready`. `""` and unknown values (also the pre-direction `repo`/`status`) mean
  `updated-desc` in every method (`Normalized`); `State.sanitized()` drops unknown saved values (no state version
  bump). Every property comes from one ordered table, `sortSpecs` (field, direction text, summary label, order,
  compare; entry 0 the fallback, each field's first entry its first direction). `Label` is the summary text
  (`sort updated ↓`, always the last summary item, never cut), `MenuLabel` the form-row text `<Field> · <direction>`.
  A non-default sort counts in `DiffersFromPreset` (tab `*`).
- Field and direction, all derived from `sortSpecs`: `SortField` (`updated`, `created`, `repo`, `status`),
  `AllSortFields()` (menu order), `SortField.Label()` (capitalised), `SortField.First()`; `Sort.Field()`,
  `Sort.DirectionLabel()` (`newest first`, `A–Z`, `blocked first`, …) and `Sort.Flipped()` (the field's other sort).
  The `s` menu (`sortMenu` in `internal/ui/sortmenu.go`) holds one sort per field row (current field → current sort,
  others → `First()`); `keys.sortFlip` (`←→`/`h l`) flips the cursor row, `enter` applies it. The form's Sort row
  cycles `AllSorts()` with wrap-around.
- Forge order: `Sort.Order()` maps to a `forge.Order` (four date orders; Repo/Status → `OrderUpdatedDesc`), sent
  as `forge.Query.Order`. Providers put it in the request and the list URL and merge their state groups with
  `forge.SortItems(items, order)` (stable sorted copy, zero dates last); the demo provider returns the same.
- `forge.ChangeRequest.CreatedAt` (moved from `Detail`; the detail header's "opened N ago" reads it) comes from
  `createdAt` in `MRFields`/`PRFields`; the detail queries no longer ask it.
- `filter.Arrange(items, sort)` always arranges: date sorts re-sort with `forge.SortItems` (a no-op on a
  forge-sorted page), Repo compares the full path case-insensitive, Status ranks by `statusRank` (conflicts: `Merge`
  conflicts or `HasConflicts` on an open or draft MR, as `MergeBlockers` words it; then an open MR with a failed
  pipeline, then the merge-status order in `mergeRankOrder`); Z–A wraps the compare in `reversed`, ready first
  compares `readyFirstRank` (ranks up to ready reversed; draft, merged, closed and unknown stay last in both
  directions). Local sorts pre-sort updated-desc and sort stably, so ties stay most recently updated first in both
  directions. The UI arranges every list response with the sort current when it arrives.
- Refetch or re-arrange: `Model.applySort` (the `s` menu, and a filter-form apply where only the sort changed,
  `onlySortChanged`, on a shown list, `canRearrangeList`; on the loading, error or blocked screen the form always
  goes through `reloadList`) saves the filter and re-arranges the loaded page at once, keeping the selection by ref.
  Only when `Order()` changes does it call `startList()` without resetting `m.list` (`listState.reordering` shows `loading…` in
  the header while the rows stay). Any other filter change goes through `reloadList` as before, so Status → updated-desc
  needs no request.
- `ShowsCreated()` (Created, both directions) switches the age column to the created date (`–` when unknown) and
  bolds the preview's Created row; `Local()` (Repo, Status, both directions) adds `sorted within the <n> loaded` to
  the capped footer.

## Changes (diff)

- `Provider.Changes(ctx, ref)` is separate from `Detail` and lazy: the UI calls it only when section `4` opens
  (`enterChanges`), through the `slotChanges` request slot, caches it in `Model.changes` per ref (dropped with a stale
  detail in `dropStaleDetails`, cleared on a driver switch), cancels it when the detail closes or another opens, and
  `r` reloads it only while section 4 is shown (keeping file and cursor). `Provider.LineURL(file, hunk, line)` builds
  the `y` link; `""` makes the UI copy `file.URL`.
- `forge.ParseDiff` reads one file's unified diff (with or without `diff --git`/`---`/`+++`): CRLF, `\ No newline at
  end of file`, empty context lines, counts that promise more than is there; lines over `forge.MaxLineRunes` (1000)
  are cut with `…`. Escapes stay in the text: `forge.Clean` cleans every new string (`ChangedFile`, `Hunk`,
  `DiffLine`, `Changes`, the `LineURL` result; `clean_test.go` checks them).
- Limits: `forge.MaxChangedFiles` = 300 (three pages of 100); `Changes.Truncated` plus `Total` (GitLab's
  `fileCount`; GitHub sends none, the UI uses the PR's `Files`) drive the banner. A file over 1000 changed lines
  (`largeDiffLines`) stays collapsed until `enter`; `ChangedFile.TooLarge` with no hunks (the forge left the diff
  out) only offers `o`.
- GitLab: GraphQL `Changes` (`webUrl diffHeadSha diffStatsSummary { fileCount } diffStats { path additions
  deletions }`, complexity 18) then REST `projects/<escaped path>/merge_requests/<iid>/diffs?page=N&per_page=100`
  through `Runner.Get` (`glab api --hostname H --method GET <endpoint>`, GitLab 15.7+, verified on 19.5: no
  `---`/`+++` lines, `Binary files a/x and b/y differ` for binaries, `too_large`/`collapsed`/`generated_file` flags;
  `diffStats` also lists a renamed file's old path). Binary = that notice; TooLarge = `too_large` or `collapsed` with
  an empty diff. File anchor `<webUrl>/diffs#<sha1(new path)>`; line link `…_<old>_<new>` (GitLab's line code: an
  added line carries the old side's next line number, a removed line the new side's).
- GitHub: REST `repos/<owner>/<repo>/pulls/<n>/files?per_page=100&page=N` through `Runner.Get` (`gh api --hostname H
  --method GET`, verified with gh 2.106.1; GitHub lists at most 3000 files). No `patch` and `changes` > 0 = too large
  (seen live on an 8434-line lock file); no `patch` and 0 changes = binary, except `renamed` (a pure rename). Status
  `removed` = deleted, `copied` = added. File anchor `<pr>/files#diff-<sha256(path)>`, line link `R<new>`/`L<old>`.
- `Runner.Get` reuses `images.Run`: 64 MiB stdout cap (`restLimit`), the 15 s request timeout (`<tool> api timed out
  after 15s`), failures through the runner's `classifyFailure` (glab's own `glab: … (HTTP 404)` is not prefixed twice).
- Threads on lines: `forge.Thread.OldSide` (GitLab `newLine` empty; GitHub `diffSide: LEFT`, asked by the detail
  query) and `Outdated` (GitHub `line` null; `Line` is then `originalLine`). `ChangedFile.LineThreads` anchors a
  thread on the first hunk line with its number on its side, by new or old path; outdated threads and threads without
  user notes anchor nowhere. The UI caches the current file's anchors (`changesState.anchors`).
- Binary images: providers set `ChangedFile.ImageURL` only for image extensions (`forge.IsImagePath`) and not for
  deleted files; the UI resolves it with `ImageSource` and fetches it through the normal image pipeline (an
  `image:<url>` slot, Kitty needs in `appendChangesImage`). GitHub's `raw_url` is on the forge host; GitLab's
  `/<project>/-/raw/<sha>/<path>` is allowed only for the MR's own project and maps to `projects/<p>/repository/files/
  <path as one escaped segment>/raw?ref=<sha>`.
- UI files: `detail_changes.go` (state, loading, keys, scrolling), `changes_view.go` (layout and drawing),
  `changes_rows.go` (unified rows, side-by-side pairs). Diff backgrounds come from `theme.Palette.Tint` over the
  `Panel` colour (herdr token `panel_bg`), so custom themes tint too.

## Demo mode

- `herdr-forge --demo` (only with `run`, not with `--host`; `--driver` picks the start, default GitLab) runs the
  real UI over `internal/demo`: `cmd/herdr-forge/demo.go` builds a `ui.Config` with one `demo.Provider` per driver
  in `config.Drivers` order, `theme.Mocha()`, `images = halfblocks` (VHS's xterm.js draws no Kitty graphics), no
  `Saver`, no `OnSwitch` (no tab rename), no socket/links, no config or herdr lookups, and openers that return
  `errDemoOpensNothing`. Images opened with `i` go to a temp dir removed on exit.
- `demo.Provider` embeds the real `gitlab`/`github` provider built on a `pictureRunner`, so `Terms`, `ParseURL`,
  `ListURL`, `LineURL`, `ImageSource` and `FetchImage` (allow-list included) are the real code; `Download` serves the
  PNGs drawn in `pictures.go` by file name (`pictureName` also reads GitLab's repository files endpoint), `GraphQL`
  and `Get` always fail (`ErrNoRequests`). `Changes` answers the showcase MR `!479` and PR `#214` from `changes.go`
  (the design's files and hunks, a thread on `PromoCodeService.php:88`, a binary banner image); other items answer
  with the not-in-the-demo error. `Me`, `List` (filtered by the query's groups, repos, people and search words, in
  the query's order via `forge.SortItems`, with `TabCounts`), `Detail` and the searches answer from the fixtures in
  `gitlab.go`/`github.go`, built relative to the start time. Each fixture's created time is its own opened age, so
  the Created sorts differ from the Updated ones.
- Tests: `demo_test.go` rejects real-looking data (hosts other than `gitlab.example.com`/`github.com`, people other
  than alice/bob/bobby/carol/dave, repos outside `acme/`, ticket keys other than `SHOP-`/`BILL-`, e-mail addresses,
  local paths) and checks the mix of states the recording relies on; `cmd/herdr-forge/demo_test.go` runs `--demo`
  and the real UI (teatest) with `gh`, `glab`, `herdr`, `git` and the openers stubbed on `PATH` to fail the test.
- Recording: `docs/demo.tape` (VHS 2.0, Menlo 14, 1400×780 ≈ 145×46 cells, Catppuccin Mocha) builds
  `/tmp/herdr-forge-demo`, records `docs/demo.gif` (~54 s, ~1.8 MB; keep it under 2 MB) and screenshots
  `docs/images/filters.png`, `sort.png` (the menu on Status, the 4th row; the tape then goes back to Updated so the
  selection stays on `!479`), `detail.png`, `changes.png` (the open thread, after `Down@60ms 13`), `github.png`
  (shrink them with the ffmpeg line in the tape's header). Look at the result (extract frames with ffmpeg) before
  committing: glyphs, nothing cut off, half-block image, made-up data only. A fixture or
  key change that moves things on screen may need the tape's `Down`/`Sleep` steps adjusted.

## Images

- Pipeline: `images.Split` cuts a description or note body into text and image refs (`![alt](src)`, a linked image,
  HTML `<img>`; never inside fenced blocks or code spans) → `Provider.ImageSource(ref, src)` resolves and sorts each
  (`forge.ImageFetch` / `ImageBrowser` / `ImageExternal` / `ImageUnusable`, shared logic in `images.Classify`) →
  `Provider.FetchImage` downloads `ImageFetch` URLs through the CLI → `images.Decode` → `images.Cache` → drawn by
  `internal/ui` (`images.go` state and fetching, `image_blocks.go` captions and geometry, `image_kitty.go` uploads,
  `image_open.go` the `i` action). The UI keeps parsed parts per body in `detailView.parts`.
- Allow-list (providers re-check it in `FetchImage` before any CLI call; `gh api` would fetch any absolute URL):
  GitHub = the forge host, plus `user-images`, `private-user-images` and `raw.githubusercontent.com` for github.com
  only (never camo, a third-party proxy); GitLab = `/<project>/uploads/<hex secret>/<file>` and
  `/-/project/<id>/uploads/…` on the forge host only, project-relative `/uploads/…` resolved against the MR's repo.
  `images.ParseHTTPS` refuses credentials, controls and `{}`/quotes/spaces (gh fills `{owner}`); GitLab escapes every
  path segment and `:` (glab fills `:id`, `:fullpath`). Changes adds the MR project's raw files on GitLab (see
  Changes); GitHub's `raw_url` needed nothing new. Other forge URLs open in the browser, other hosts are never
  requested.
- CLI calls: `gh api --hostname H --method GET <absolute url>` (follows the user-attachments redirect, verified with
  gh 2.106.1), `glab api --hostname H --method GET projects/<escaped path|id>/uploads/<secret>/<file>` (uploads API,
  GitLab 17.4+, verified on 19.5; the web `/uploads` URL answers the sign-in page). Both go through `images.Run`:
  stdout capped at `images.MaxBytes` (the CLI is stopped past it; never embed `bytes.Buffer` in the writer, its
  `ReadFrom` bypasses the cap), 20 s timeout, then the runner's own `classifyFailure`.
- Limits: 10 MiB, `DecodeConfig` before decoding (> 8000 px a side or > 40 Mpx refused), PNG/JPEG/GIF first frame
  + WebP/BMP/TIFF (`golang.org/x/image`), 3 concurrent downloads, 20 downloadable images per detail, LRU 96 MiB
  (original bytes + a ≤ 2048 px display copy). Each download is its own request slot `image:<url>` sharing the
  `imageResult` type; failures stay until `r`.
- Drawing: images are text in `View().Content`, so scrolling, clipping, overlays and goldens need nothing special.
  Half blocks (`images.HalfBlocks`, `▀` fg/bg per pixel pair, SGR only) are the default. Kitty: one
  `a=T,U=1,f=100,q=2` upload per (url, box) via `tea.Raw` (built in a command goroutine with
  `charmbracelet/x/ansi/kitty`, from pixels only), cells are U+10EEEE + row/column diacritics with the id (16–255)
  as 256-colour foreground; `syncKitty` runs after every `Update`, uploads what the open detail needs and deletes
  (`a=d,d=I`) what it no longer needs (closed detail, resize); `quit` deletes everything first. Never let Kitty
  APC go through `keepOnlyStyling` or provider strings.
- Detection: `tea.RequestImageSupport` (once, from `begin`) makes Bubble Tea send the Kitty query, XTVERSION, cell
  size and DA1 with a 1 s timeout; the model reads the `uv.KittyGraphicsEvent` reply and `tea.ImageSupportMsg`.
  Kitty when Bubble Tea picked it (kitty, Ghostty) or a herdr pane (`TERM_PROGRAM=herdr`) answered OK: herdr
  0.9.5's pane emulator is libghostty-vt, turns placeholder runs into placements on the outer terminal and renders
  placeholder cells as blanks (read in herdr's source: `crates/ghostty-vt` `kitty_virtual_image_placements`,
  `src/pane/terminal.rs`). Bubble Tea's own `View.Images` is not used: it trusts Kitty only by terminal name and
  draws over overlays. Config `images = auto|halfblocks|off`. Not yet seen live through herdr on iTerm2.
- Geometry: Overview images fit the description column and `min(20, body height − 2)` rows; note images
  `min(width − replyIndent, 80)` × `min(12, clipped area − 1)` for every note, so one upload serves replies too.

## GitLab provider

- Every GraphQL request is `glab api graphql --hostname <host> --header "Content-Type: application/json" --input -`
  with a `{"query","variables"}` body on stdin; the only REST call is the diff page (`Runner.Get`, see Changes).
  Never read or pass a token; never use `glab api --field` (it cannot send arrays and treats `@x` as a file). Without the header GitLab answers "Unexpected end of document".
- Decode stdout before looking at the exit code: data + errors → `forge.PartialError` (data kept), errors only →
  graphQL error (auth-like messages → `ErrUnauthorized`), no JSON → classify stderr. A parent-context cancel
  returns `context.Canceled`, not `ErrTimeout`.
- GitLab's query complexity limit is 250. The list is one request per state group plus one count-only request for
  the other tabs, run concurrently; a failed group request fails the list, a failed or malformed count request only
  drops `TabCounts` and adds a `PartialError` message; `projects(fullPaths:)` uses `first: len(repos)` (cost grows with it, at most 50
  paths). Measure `queryComplexity` before adding fields to `MRFields`.
- People are picked, not typed: `Provider.SearchUsers` feeds the user picker (GitLab: `users(search:, active: true,
  humans: true, first: 20)`, cost 15; blank text sends nothing).
- Usernames, repos and the search text go in GraphQL variables; only controlled values (state, draft, sort, first)
  are literals. The list's `sort:` is `UPDATED_DESC|UPDATED_ASC|CREATED_DESC|CREATED_ASC` from `sortByOrder` in
  `mapping.go` (`""` and unknown → `UPDATED_DESC`; the count-only `TabCounts` request has none); `ListURL`'s `sort=`
  is `webSort` (`updated_desc|updated_asc|created_date|created_asc`, the web list's own keys; not verified live).
  Declare only the variables a document uses. Search sends `search` only: GitLab's default `in` already covers title
  and description.
- Enum tables live in `mapping.go`; `schema_test.go` fails when a value in `testdata/schema/` has no explicit
  mapping. Unknown values map to a safe default, never panic.

## GitHub provider

- `internal/github` implements `forge.Provider` through `gh` (verified with 2.106.1). `Terms`: GitHub / PR / PRs /
  pull requests / `#` / `gh` / `Checks`, `ExactApprovals` false; a ref is `owner/repo` + number; `DefaultHost` is
  `github.com`, GHE goes through the same `--hostname`.
- Every GraphQL request is `gh api graphql --hostname <host> --input -` with a `{"query","variables"}` body on stdin
  (the files of a PR are the one REST call, see Changes). gh needs no Content-Type header (verified). Decode stdout before the exit code, like the GitLab runner: gh exits 1
  on GraphQL errors but still prints the JSON (data + errors → `forge.PartialError`). Failure classes from real
  gh output in `testdata/gh/`: `gh auth login` / `Bad credentials (HTTP 401)` / `HTTP 403` → `forge.AuthError`
  (not when the text says "rate limit"), `error connecting to <host>` → `ErrNetwork`, `HTTP 502`/`504` →
  `ErrTimeout` (GitHub's own 10 s limit on heavy searches; the next refresh usually succeeds).
- Lists use `search(type: ISSUE)`, one document per state group plus one `TabCounts` document of
  `search(first: 0) { issueCount }` aliases, run concurrently. Query string: `is:pr archived:false <state>
  repo:… assignee:… review-requested:… author:… <"quoted" words> in:title,body sort:<order>`; states are
  `is:open` (+ `draft:false`/`draft:true`), `is:merged`, `is:closed is:unmerged`. Several `repo:` qualifiers OR.
  `<order>` is `updated-desc|updated-asc|created-desc|created-asc` from `sortByOrder` in `mapping.go` (`""` and
  unknown → `updated-desc`); the `TabCounts` searches and `ListURL` carry it too.
  "Reviewer" means `review-requested:`: a PR leaves the Review tab once the reviewer has reviewed.
- Search strings are built from user input, so logins and repos are validated (`loginPattern`,
  `repoNamePattern`; invalid → `errInvalidLogin`/`errInvalidRepo`, no request) and every search word is quoted
  with `"` and `\` dropped, so text cannot add qualifiers, `-`, `OR` or `NOT`. The whole string still goes in a
  GraphQL variable.
- Search never errors on a missing repo or user, it just finds nothing, so the first group's document also asks
  `search(type: REPOSITORY, query: "repo:… fork:true")` (→ `MissingRepos`) and, for a non-viewer root person,
  `user(login:)` (null → `forge.UserNotFoundError`).
- Cost: list document 1 point (30 nodes; 50 cost 2), `TabCounts` 1 for up to 9 searches, Detail 1, everything
  else 1; the GraphQL budget is 5000 points/hour. Page size is 30 and `mergeable`/`mergeStateStatus` are asked
  only by the open document (`MergeFields`): mergeability is computed on demand and made 50-node searches hit
  HTTP 502. Measure with `rateLimit { cost }` and time a cold query before adding list fields.
- Mapping (tables in `mapping.go`, `schema_test.go` guards every enum in `testdata/schema/` and the fields and
  arguments the documents use):
  - merge: merged/closed/draft first, then `mergeable: CONFLICTING` → conflicts, then `mergeStateStatus`
    (CLEAN/HAS_HOOKS/UNSTABLE → ready, UNKNOWN → checking, DIRTY → conflicts, BEHIND → rebase, BLOCKED → approval
    when `reviewDecision` wants a review, else pipeline when the rollup is not SUCCESS, else blocked). BEHIND also
    sets `Diverged` and `NeedsRebase`; GitHub has no other "behind" signal in GraphQL.
  - approvals: GitHub exposes no "N of M required". `ApprovalsGiven` = reviewers whose latest review is APPROVED
    (re-requested reviewers count as pending); `ApprovalsRequired` = given + 1 when `reviewDecision` is
    REVIEW_REQUIRED or CHANGES_REQUESTED, else given. So the counts mean "at least one more"; the UI therefore shows
    the review decision, not the counts (`ExactApprovals` false).
  - reviewers: `latestReviews` (COMMENTED → reviewed, PENDING → started, DISMISSED → pending) then
    `reviewRequests` (users, bots, mannequins, teams as `org/team`) as pending.
  - checks: `statusCheckRollup.state` is the pipeline status (PENDING → running, EXPECTED → pending, ERROR →
    failed). Detail turns its contexts into stages: one per Actions workflow name, per check app, and one
    `statuses` stage for commit statuses; a job's status comes from its conclusion, else its check status. The
    pipeline ID and duration are set only when every check belongs to one workflow run; with an empty ID the
    UI header is just `Checks` (`PipelineNoun`), else `Checks #<run>`.
  - threads: review threads (resolvable; `line`, else `originalLine` and `Outdated` when outdated; `diffSide` LEFT
    → `OldSide`), PR comments and non-empty
    submitted review bodies (both non-resolvable), sorted by time. Each list is capped at 100;
    `ThreadsTruncated` reports any cut. Comments count = `totalCommentsCount`.
- `SearchRepos`: blank → `viewer.repositories` (owner, collaborator, org member; pushed desc); `owner/text` →
  `user:owner`; other text → `in:name` scoped to `user:@me` plus `org:` for each viewer organization (loaded once
  per provider). `SearchUsers` → `search(type: USER)` with `type:user`; exact logins rank first.
- `ListURL` → `https://<host>/pulls?q=<same query>`; several state groups only when they are all states, merged +
  closed (`is:closed`) or open + closed (`is:unmerged`), else `""`.
- Fixtures: `testdata/recorded/` holds real responses scrubbed as `testdata/README.md` describes; the user's real
  login must never appear in `testdata/`.

## UI

- Root model `*ui.Model` with pointer receivers. Key routing order in `handleKey`: `ctrl+c`, help, repo picker,
  user picker, filter form, search box (`/`), sort menu (`s`), `q`, detail, list. Overlays and the search box swallow
  every other key.
- Drivers (`drivers.go`): `ui.Config.Drivers` + `Active`; the model keeps the active driver's provider, terms, host,
  state and saver in its usual fields. `d` (list incl. its error states, and the setup screen) calls
  `activateDriver`: write `m.state` back into the driver, `cancelAll`, clear view/overlays/detail cache, load the
  next driver, `begin()` (Me then list; the 1 s clock is started only when not already ticking, `m.ticking`), and
  run `Config.OnSwitch(id)` as a command (cmd: remember the driver, rename the tab; an error is a footer warning).
  `ui.Config.SetupErr` is global (config file) and disables the switch; `Driver.SetupErr` is per driver.
- Links: `routeLink` asks each driver's `ParseURL`, active first; another driver is activated before the detail
  opens (also from the setup screen, which keeps listening for links). No driver → `linkError`: a driver whose host
  matches says `<Noun> link not recognised`, else the active driver's "on another host" text.
- Async work goes through `issue(m.requests, slot, fn)`: each slot (`slotMe`, `slotList`, `slotDetail`,
  `slotRepos`, `slotUsers`, one `image:<url>` per download) cancels its previous request and `Update` drops
  responses that are not the slot's current one, so handlers never see stale data. Each slot's result type must be
  unique, except the image slots, which share `imageResult` and carry their URL.
- Timers go through `m.after` (defaults to `tea.Tick`) so tests get ticks back as messages without sleeping.
  One 1 s clock tick drives the "updated Ns ago" label and the 60 s auto-refresh. Do not pause refresh on blur:
  herdr's focus events are unreliable.
- Key bindings live in `keys.go`; each view returns its hint list in footer order. Keep `help.go`, the footer hints,
  `docs/design/states.md` and the README's key list in sync.
- Texts and colours come from `docs/design/states.md`; new texts get documented there in the same change. Colours
  only from `theme.Palette` via `styles`; status labels and glyphs from `labels.go`.
- Notes and other per-frame text are painted with `painter`/`segment` so the selection background survives inner
  colours; glamour is used only for the Overview description.
- Tests: the `harness` in `app_test.go` (fake provider, saver, clock, opener) drives the model synchronously;
  goldens compare `View().Content` (raw ANSI) at 140×40 via `requireGolden`. Any new `forge.Provider` fake needs
  every interface method, including `ListURL`, `ImageSource` and `FetchImage`; `imageHarness`/`kittyHarness` in
  `images_test.go` add made-up PNGs and the Kitty answer.

## herdr integration (verified on herdr 0.9.3)

- A plugin pane closes the moment its process exits, so `run` never exits on a setup or load error: it shows the
  error inside the TUI (setup screen, error box or footer warning) and quits on a key.
- `[[build]]` does not run on `plugin link`, action invoke or pane open (verified); it is expected to run on GitHub
  `install`/`update` (herdr 0.9.5 help and binary strings: preview, confirmation, per-platform build commands,
  "plugin build failed", abort when the build changed `herdr-plugin.toml`), which is not verified live yet.
- Plugin commands run from the plugin root with the herdr server's PATH. Actions get the **focused** pane's
  `HERDR_PANE_ID`; only a plugin pane's own `HERDR_PANE_ID` identifies the MR browser, so `toggle`/`open-url` find
  it through its workspace's socket (newline-delimited JSON, ops `ping` and `open`).
- One browser per herdr workspace. The action's workspace is `herdr.InvokingWorkspace`: `workspace_id` from
  `HERDR_PLUGIN_CONTEXT_JSON`, else `HERDR_WORKSPACE_ID`, else the focused pane's workspace in `herdr pane list`;
  the browser resolves its own with `herdr.ResolveWorkspace` (pane list first, `HERDR_WORKSPACE_ID` fallback, once
  at startup). The socket is `<state dir>/ws-<sha256(id)[:12 hex]>.sock` (fixed length, far below macOS's 104-byte
  limit) with its `.lock` next to it; the id is fine there because sockets live only as long as the process. With no
  workspace at all (outside herdr, failed lookup) everything falls back to `herdr-forge.sock` and `state.json`.
- State is keyed by the workspace **label** from `herdr workspace list` (ids such as `wK` are renumbered after a
  session restore; labels persist), not by cwd: `workspace_cwd` exists only in an action's context JSON, which a
  restored browser never sees. Labels are not unique, so the n-th workspace with a label in list order gets
  `label#n`; a blank label or a failed lookup gives `id:<id>` (a `workspace:` footer warning). A rename starts a
  fresh state; never fail on it. Per `herdr api schema --json` (0.9.5) the context JSON also carries
  `workspace_label`, `workspace_cwd` and `tab_id`; `workspace list` has `workspace_id`, `label`, `number`, no cwd.
- `herdr plugin pane open` without `--workspace` opens in the user's active workspace; `toggle`/`open-url` always
  pass `--workspace <id>` when they know it. `--env K=V` reaches the pane.
- `herdr plugin pane open --focus` and `herdr plugin pane focus` mark the pane focused on the server but do not move
  an attached client's view; `herdr tab focus <tab_id>` does. Pane and tab ids change after a close and reopen
  (a lookup by an old id gives `pane_not_found`) and a pane can move tabs (`herdr pane move --tab`), so the tab is
  resolved fresh each time: `herdr.ResolveTab` looks the pane up in `herdr pane list` and falls back to
  `HERDR_TAB_ID` (fixed at spawn) only when that fails. The socket reply carries the live instance's `tab_id`;
  `toggle`/`open-url` call `plugin pane focus` and then `tab focus` (a reply without `tab_id` focuses the pane only).
- Focus only on an explicit user action: `toggle`/`open-url` cold-open the pane with `--env HERDR_FORGE_FOCUS=1`
  and `run` focuses its own tab only then (also a second `run` focusing the live tab); session restore, a manual
  `plugin pane open` or another client never moves the view. `run` always renames its own tab to the provider's
  `Terms.Name` ("GitHub"/"GitLab"; herdr otherwise labels it with a number), and again on every driver switch
  (`renameOwnTab` without focus, tab resolved fresh). Rename/focus failures are a `tab:` footer warning.
- Cold-start hand-off: when nothing answers on the socket, `open-url` opens the pane with
  `--env HERDR_FORGE_OPEN_URL=<url>` and `--env HERDR_FORGE_FROM_PANE=<pane>`, and `run` reads both as its startup
  link. The source pane comes from `HERDR_PLUGIN_CONTEXT_JSON` (`focused_pane_id` + `focused_pane_agent`); invalid
  JSON only drops it.
- `herdr.Listen` holds an exclusive lock on the workspace socket's `.lock` for the server's lifetime, so concurrent runs in
  one workspace cannot steal each other's socket and browsers in different workspaces never share one. A second `run`
  in the same workspace (also one started by a cold-start `open-url` racing a slow live instance) forwards its
  startup link to the live pane, focuses it and exits; if the live pane cannot be focused it starts its own UI with a
  `hand-off:` warning. `toggle` opens a new pane when focusing fails. `toggle` never looks at another workspace's
  socket, so it never moves the view to another workspace.
- Link handler patterns are unanchored regex searches over the detected URL; the first matching handler in
  manifest order wins. herdr detects plain-text URLs with a scheme, not OSC 8 hyperlinks.
- No key binding calls a plugin action directly: users bind `[[keys.command]] type = "shell"` running
  `herdr plugin action invoke toggle --plugin herdr-forge`.
- OSC 52 from a plugin pane reaches the host clipboard; no `pbcopy` fallback.
- Never run bare `herdr`, and never open, focus or close panes in a live session to test: everything herdr-facing
  goes through the injectable `herdr.Runner` in tests.
- Manifest ids (pane, action, link handler) must be unique across the whole file, even between entries with
  disjoint `platforms` (herdr 0.9.5 `src/app/api/plugins/manifest.rs`), so Windows has its own `-windows` entries
  running `bin/herdr-forge.exe`; unix keeps `browser`, `toggle`, `open-url`, `gitlab-mr`, `github-pr` with
  `bin/herdr-forge`. Link handlers: `gitlab-mr` `^https://[^/\s]+/\S+/-/merge_requests/\d+` and `github-pr`
  `^https://[^/\s]+/[^/\s]+/[^/\s]+/pull/\d+` (anchored, host-agnostic), both on the `open-url` action; the
  UI, not the pattern, decides which driver takes a URL.
  `herdr.BrowserEntrypoint(goos)` picks the pane id for `plugin pane open`; `manifest_test.go` checks ids, binaries,
  builds and link handlers per platform. herdr skips link handlers and builds of other platforms.
- Socket paths in tests come from `os.MkdirTemp("", "hf")`: `t.TempDir()` paths can exceed macOS's 104-byte unix
  socket limit.

## Persistence and theme

- `store.Dir()` = `HERDR_PLUGIN_STATE_DIR`, else `~/.config/herdr-forge`. `store.OpenWorkspace(key)` keeps one file
  per workspace key at `workspaces/<sanitised key, ≤ 40 chars>-<sha256[:8 hex]>.json`; a missing file loads the
  legacy `state.json` as its starting state (read only, never rewritten from a workspace); key `""` is `state.json`
  itself. Files are written atomically (temp file + rename, 0600). Missing or corrupt files give defaults plus a
  non-fatal warning; never fail startup.
- File layout (version 2): `{"version": 2, "driver": "<remembered>", "drivers": {"github": State, "gitlab": State}}`.
  `Store.Load()` returns `store.Saved` (cached under a mutex); `Saved.State(id)` gives `Default()` for a driver
  without state; `Store.Driver(id)` is that driver's `ui.StateSaver`; `Store.Remember(id)` writes the driver. Every
  write rewrites the whole file from the cached copy (loading first if needed), so one driver's save never drops
  another's state. A file with `version` < 2 is the old single-GitLab layout: its top-level `active_tab`/`filters`
  become `drivers.gitlab` (`store.LegacyDriver`) with its own `version` kept, and the next save writes version 2.
- A driver state's own `version` ≤ 0 predates editable presets: `State.Upgrade(me)` (run once `Me` is known) sets
  each preset tab's own person to the viewer, as those releases did on every load.
- `theme` finds herdr's config the way herdr 0.9.5 does (`src/config/io.rs`): `HERDR_CONFIG_PATH`, else
  `$XDG_CONFIG_HOME/herdr/config.toml`, else (Windows only) `%APPDATA%\herdr` then `%USERPROFILE%\AppData\Roaming\herdr`,
  else `$HOME/.config/herdr/config.toml`. Only catppuccin mocha is built in;
  `[theme.custom]` tokens override it (`panel_bg` is the pane colour, used only to derive tints), `[theme] name` is
  ignored.

## Platforms

- macOS, Linux and Windows 10 1803+ (unix sockets). Only macOS has run in a live herdr; Linux runs the suite in
  Docker; Windows runs the suite only in CI (`windows-latest`, not yet seen passing when this was written), so keep
  Windows code small and table-test its logic with a `goos` argument that runs anywhere.
- Per-OS code lives in build-tagged files: `internal/herdr/lock_unix.go` (`//go:build unix`, `flock`) and
  `lock_windows.go` (`LockFileEx` with `LOCKFILE_EXCLUSIVE_LOCK|LOCKFILE_FAIL_IMMEDIATELY`, explicit unlock before
  close because Windows may release a closed handle's lock late). Both map "held elsewhere" to `errLocked`;
  `lock_test.go` runs on every OS.
- Functions taking `goos`: `ui.openCommand` (`open` / `rundll32 url.dll,FileProtocolHandler` / `xdg-open`; never
  `cmd /c start`, which splits URLs at `&`; also opens the image files `i` writes under `<state dir>/images`),
  `herdr.BrowserEntrypoint`, `theme.configPath`.
- A socket that cannot be created (old Windows, path over the 104/108-byte limit) is a `hand-off:` footer warning;
  the UI still runs. Tests that cannot run on Windows (`/bin/sh`, unix file modes) skip or guard on `runtime.GOOS`;
  paths in tests go through `filepath`, and home-dir tests set both `HOME` and `USERPROFILE`.

## Conventions

- Style: no comments unless they explain a non-obvious why; multiline `if` with braces and a blank line before
  it; small single-purpose functions; plain slices over sets; `gofmt`.
- Dependencies: Charm v2 modules (`bubbletea`, `bubbles`, `lipgloss`, `glamour`, `ultraviolet` for the Kitty reply
  event only), `teatest/v2`, `charmbracelet/x/ansi` (incl. `ansi/kitty`), `BurntSushi/toml`, `golang.org/x/sys`
  (Windows file lock only) and `golang.org/x/image` (WebP/BMP/TIFF decoding and scaling) only. Ask before adding
  any other module.
- Every change comes with tests: table tests where inputs vary, goldens for anything drawn.
- Public repo: test data, docs, examples and the demo fixtures (`internal/demo`) use made-up data only — hosts `gitlab.example.com`, `github.com` /
  `github.example.com`, users
  `alice`/`bob`/`carol`, projects `acme/*`, ticket keys like `SHOP-123`. Recorded GitLab responses are scrubbed
  before they are saved (rules in `internal/gitlab/testdata/README.md`); raw recordings never enter the repo.
- Commits: Conventional Commits, subject at most 72 characters, imperative, no trailing period.
