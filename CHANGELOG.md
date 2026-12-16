# Changelog

All notable changes to herdr-forge are documented here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.3.0] - 2026-12-16

### Added

- Sorts for every list, on `s` (a menu) and on the filter form's Sort row: four fields, each with two directions
  — Updated (newest first, the default, or oldest first), Created (newest or oldest first), Repo (A–Z or Z–A) and
  Status (blocked first or ready first). In the menu `↑` `↓` pick the field and `←` `→` flip its direction. Updated
  and Created are sorted by the forge, so a capped list loads the rows of that order; Repo and Status rearrange the
  loaded rows without a request. The summary line shows the sort, the age column and preview follow its date
  (`Created` and `Updated` in the preview), and each list keeps its sort per forge across restarts.

## [0.2.0] - 2026-12-14

### Added

- Detail section `4 Changes` (`+A −D` on its tab): the changed files and a unified or side-by-side diff with old
  and new line numbers; review threads open inline under their line, `]`/`[` move between files and `n`/`p`
  between hunks, `tab` hides the file list, `y` copies a link to the line and `o` opens the file, thread or full
  diff in the browser. Binary images are drawn, diffs over 1000 changed lines load on `enter`, and more than 300
  changed files show a banner. The diff loads only when the section opens (GitHub `pulls/<n>/files`, GitLab
  `merge_requests/<iid>/diffs` plus GraphQL `diffStats`).
- `--demo` runs the tab with built-in sample data (no `gh`, `glab`, herdr or network), used for the README's demo
  GIF and screenshots (`vhs docs/demo.tape`).

## [0.1.0] - 2026-12-12

First public release.

### Added

- A herdr tab that lists GitHub pull requests (through `gh`) and GitLab merge requests (through `glab`); `d`
  switches the tab between the two in place.
- Four lists per provider: assigned to me, review requested, authored by me and a custom one. Every list has
  editable filters (states, up to 50 repos, assignee, reviewer, author) and a title and description search.
- Repo and user pickers that search the forge as you type.
- A detail view per PR or MR: Overview (merge status, conflicts, checks or pipeline, approvals and the description
  as markdown), Discussions (threads with file and line, replies and system notes) and Pipeline or Checks (stages
  and jobs, with the first failed job selected).
- Inline images in descriptions and comments: Kitty graphics when the terminal supports them, coloured half
  blocks otherwise; `i` opens the marked image. Only images on the forge are downloaded, through `gh`/`glab`.
- Link handlers: a PR or MR URL clicked in any herdr pane opens in that workspace's tab.
- One tab per herdr workspace with its own lists, filters and search, kept across restarts.
- A `toggle` action to bind to a key, and an `open-url` action for the link handlers.
- A plugin config file with the default provider, a host per provider and the image mode.
- herdr theme support: catppuccin mocha with `[theme.custom]` overrides.
- Installation through `herdr plugin install`: the build step downloads the release binary for the platform and
  verifies its SHA-256 checksum, or builds from source when Go is installed and no release binary is available.
- `herdr-forge --version`.

[Unreleased]: https://github.com/Ribas160/herdr-forge/compare/v0.3.0...HEAD
[0.3.0]: https://github.com/Ribas160/herdr-forge/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/Ribas160/herdr-forge/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/Ribas160/herdr-forge/releases/tag/v0.1.0
