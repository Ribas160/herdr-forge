# herdr-forge

Browse GitHub pull requests and GitLab merge requests in a [herdr](https://herdr.dev) tab.

![herdr-forge demo](docs/demo.gif)

<sub>Recorded from `herdr-forge --demo`: made-up sample data, no real forge. It shows the plugin's own screen;
in herdr it fills a tab below herdr's tab bar.</sub>

herdr-forge is a herdr plugin. It opens a tab where you pick a list of pull requests (PRs) or merge requests (MRs),
open one, and read its description, discussions, merge status, checks or pipeline and its diff without leaving the
terminal. It only reads: nothing is ever written to GitHub or GitLab.

- **Two forges, one tab.** GitHub through [`gh`](https://cli.github.com), GitLab through
  [`glab`](https://gitlab.com/gitlab-org/cli); `d` switches the tab between them. GitHub Enterprise and
  self-hosted GitLab work too.
- **Lists that fit how you work.** Assigned to me, review requested, authored by me and a custom list, each with
  editable filters (states, up to 50 repos, assignee, reviewer, author) and a title and description search.
- **The whole PR or MR.** Merge status, conflicts, rebase need, approvals, the description as markdown, every
  discussion thread with its file and line, the pipeline or checks with the first failed job selected, and the
  diff with review threads on their lines (unified or side by side).
- **Inline images** from descriptions and comments: real pictures on terminals with Kitty graphics, coloured
  half blocks elsewhere.
- **Links open here.** Click a PR or MR URL in any herdr pane (an agent that just pushed a branch, say) and it
  opens in this workspace's tab.
- **One tab per herdr workspace**, each with its own lists and filters, kept across restarts.
- **Your existing login.** Every request goes through `gh` or `glab`; herdr-forge never reads or stores a token.

## Contents

- [Requirements](#requirements)
- [Install](#install)
- [Key binding](#key-binding)
- [Configuration](#configuration)
- [Using it](#using-it)
- [Keys](#keys)
- [GitHub and GitLab differences](#github-and-gitlab-differences)
- [Images](#images)
- [Privacy and security](#privacy-and-security)
- [Platforms](#platforms)
- [Troubleshooting](#troubleshooting)
- [Files](#files)
- [Command line](#command-line)
- [Limits](#limits)
- [Development](#development)
- [Contributing](#contributing) and [License](#license)

## Requirements

- **herdr 0.9.3 or later** (the manifest's `min_herdr_version`).
- **For GitHub:** `gh`, logged in: `gh auth login` (GitHub Enterprise: `gh auth login --hostname
  github.example.com`). Tested with gh 2.106.
- **For GitLab:** `glab`, logged in to your GitLab host: `glab auth login --hostname gitlab.example.com`. Tested
  with glab 1.108. Images in MRs need GitLab 17.4 or later.
- You only need the CLI of the forge you use; the other forge's screen tells you what is missing.
- **No Go needed** when you install a release: the install step downloads a prebuilt binary. Go 1.27 or later is
  needed only to build from source.
- The install step on macOS and Linux needs `curl` or `wget` and `sha256sum` or `shasum` (all present on stock
  macOS and on most Linux distributions); on Windows it uses Windows PowerShell 5.1, which ships with Windows.
- For pictures instead of half-block thumbnails: herdr's Kitty graphics on (the default) and an outer terminal that
  draws Kitty graphics, see [Images](#images).
- `o` opens your browser with `open` (macOS), `xdg-open` (Linux, from xdg-utils) or `rundll32` (Windows). `y` copies
  through OSC 52, so the terminal running herdr must accept OSC 52 clipboard writes.

## Install

```sh
herdr plugin install Ribas160/herdr-forge
```

herdr fetches the plugin from GitHub (the default branch; `--ref v0.2.0` pins a release tag), shows a preview of
what it is about to install and asks you to confirm (`-y` skips the question). It then runs the plugin's build
step:

- macOS and Linux: `sh scripts/install.sh`
- Windows: `powershell -NoProfile -ExecutionPolicy Bypass -File scripts/install.ps1`

Both scripts do the same small job, and you can read them before confirming: they take the `version` from
`herdr-plugin.toml`, download `herdr-forge-<os>-<arch>` (`.exe` on Windows) and `checksums.txt` from the GitHub
release `v<version>` of this repo, check the binary's SHA-256 against `checksums.txt`, and place it at
`bin/herdr-forge` (`bin/herdr-forge.exe`). A binary whose checksum does not match is never installed. When there is no
release binary for your platform (or no release for that version yet) and Go is installed, they build from source
with `go build` instead; without Go they stop with a message saying what to install. Nothing else is downloaded or
run.

Then [bind a key](#key-binding) and, if you use GitLab or GitHub Enterprise, check the
[configuration](#configuration).

> [!NOTE]
> The install scripts are tested, but installing through `herdr plugin install` itself has not been tried against
> a published release yet. If it fails, `herdr plugin log list --plugin herdr-forge` shows the build output; please
> [open an issue](https://github.com/Ribas160/herdr-forge/issues).

**Update:**

```sh
herdr plugin update herdr-forge
```

This fetches the new version and runs the build step again, which downloads the binary of the new release. A tab
that is already open keeps the old binary until you close it (`q`) and open it again.

**Uninstall:**

```sh
herdr plugin uninstall herdr-forge
```

Your settings and saved lists stay in the plugin's config and state directories (see [Files](#files)); delete them
by hand if you want them gone.

### From source, for development

```sh
git clone https://github.com/Ribas160/herdr-forge ~/src/herdr-forge
cd ~/src/herdr-forge
go build -o bin/herdr-forge ./cmd/herdr-forge
herdr plugin link "$PWD"
```

On Windows (PowerShell) the binary is `bin/herdr-forge.exe`:

```powershell
git clone https://github.com/Ribas160/herdr-forge $HOME\src\herdr-forge
cd $HOME\src\herdr-forge
go build -o bin/herdr-forge.exe ./cmd/herdr-forge
herdr plugin link $PWD
```

`herdr plugin link` does **not** run the build step, so build first (or run `sh scripts/install.sh`, which builds
from source when no release matches). After `git pull`, run `go build` again. After a change to
`herdr-plugin.toml` (a new link handler, say), run `herdr plugin link "$PWD"` again so herdr reads it. To remove a
linked plugin: `herdr plugin unlink herdr-forge`.

## Key binding

herdr has no key binding that calls a plugin action directly, so bind a shell command that invokes the `toggle`
action. In herdr's config (`~/.config/herdr/config.toml`, on Windows `%APPDATA%\herdr\config.toml`):

```toml
[[keys.command]]
key = "prefix+f"
type = "shell"
command = "herdr plugin action invoke toggle --plugin herdr-forge"
```

On Windows the action is called `toggle-windows` (herdr needs ids that are unique across platforms):

```toml
[[keys.command]]
key = "prefix+f"
type = "shell"
command = "herdr plugin action invoke toggle-windows --plugin herdr-forge"
```

`toggle` switches your view to the herdr-forge tab of the workspace you are in, or opens one there. It never takes
you to another workspace. The tab is named after the forge it shows: "GitHub" or "GitLab".

Without a binding, `herdr plugin pane open --plugin herdr-forge --entrypoint browser --placement tab` opens the tab
(entrypoint `browser-windows` on Windows); it does not move your view.

## Configuration

Everything works without a config file: the tab starts on GitHub at github.com (or `$GH_HOST`) and uses glab's
default host for GitLab. To change that, create `config.toml` in the plugin's config directory, which this command
prints:

```sh
herdr plugin config-dir herdr-forge
```

By default that is `~/.config/herdr/plugins/config/herdr-forge/` (under `$XDG_CONFIG_HOME/herdr/` when set; on
Windows `%APPDATA%\herdr\plugins\config\herdr-forge\`). Every key is optional:

```toml
driver = "gitlab"            # forge a new tab starts with: "github" (default) or "gitlab"
images = "auto"              # "auto" (default), "halfblocks" or "off", see Images

[github]
host = "github.example.com"  # GitHub Enterprise; default: $GH_HOST, else github.com

[gitlab]
host = "gitlab.example.com"  # default: glab's default host (glab config get host)
```

The file is read when the tab starts: close the tab (`q`) and open it again after an edit. An unknown `driver` or
`images` value, or a file that is not valid TOML, shows "Can't start herdr-forge" naming the file; unknown keys are
a footer warning.

Which forge a tab starts with, first match wins:

1. the forge this workspace's tab was last switched to (with `d`, or by a link to the other forge)
2. `driver` in the config file
3. GitHub

**Self-hosted GitLab:** set `[gitlab] host`, or set glab's default host once with
`glab config set host gitlab.example.com --global`. With no GitLab host at all the GitLab screen explains these
options; `d` goes back to GitHub. herdr-forge talks to one host per forge, over `https`.

**Theme:** herdr-forge reads herdr's own config (`$HERDR_CONFIG_PATH`, else `$XDG_CONFIG_HOME/herdr/config.toml`,
else `~/.config/herdr/config.toml`; on Windows `%APPDATA%\herdr\config.toml` first) and draws in catppuccin mocha,
herdr's default theme. `[theme.custom]` overrides apply on top (`selection_bg`, `surface1`, `text`, `subtext0`,
`overlay1`, `accent`, `green`, `red`, `yellow`, `peach`, `mauve`, `teal`, as `#rrggbb`, `rgb(r, g, b)`, an ANSI
colour name or `reset`). Other herdr themes (`[theme] name`) and `[theme.custom.light]`/`[theme.custom.dark]` are
not supported yet: the tab stays in mocha colours.

## Using it

### Lists

Four lists, switched with `1`-`4`:

| Key | List | Starts with |
|---|---|---|
| `1` | Assigned to me | PRs / MRs assigned to you |
| `2` | Review requested | PRs / MRs where you are a reviewer |
| `3` | Authored by me | PRs / MRs you opened |
| `4` | Custom | nothing: any assignee, reviewer and author you pick, in any repos |

The lists are presets: each keeps its own filters (`f`), and every field is editable on every list:

- **States:** Open and Draft by default; Merged and Closed on demand.
- **Repos:** all by default; `R` picks up to 50 from a search (the 20 best matches per search).
- **Assignee, reviewer, author:** empty means anyone. `space` on the row opens a user picker with `any`, you, and
  a search by name or username.
- **Search:** `/` searches titles and descriptions; the list reloads 300 ms after you stop typing.
- **Sort:** Updated · newest first by default; `s` or the Sort row picks another (see [Sorting](#sorting)).

![The filter form of the Assigned to me list with Merged added and @bob as reviewer](docs/images/filters.png)

A filter needs at least one repo or one person. A list whose filters differ from its preset shows `*` after its name;
`ctrl+r` in the filter form (then `enter`) resets it.

The list refreshes every 60 seconds and keeps your selection; `r` refreshes at once. Each state shows its first 50
MRs (GitLab) or 30 PRs (GitHub) in the list's sort; past that the footer says so and `o` opens the full list on the
forge, in the same sort (Updated · newest first for Repo and Status), when the forge has one page for that filter.

### Sorting

`s` opens the sort menu of the current list: one row per field, each with two directions. `↑` `↓` pick the field,
`←` `→` flip its direction and `enter` applies it. The Sort row of the filter form (`←` `→`) steps through all eight
sorts. The summary line shows the sort last (`sort updated ↓`).

| Field | Directions | Summary | Sorted by |
|---|---|---|---|
| Updated | newest first (default) · oldest first | `updated ↓` · `updated ↑` | the forge |
| Created | newest first · oldest first | `created ↓` · `created ↑` | the forge |
| Repo | A–Z · Z–A | `repo A–Z` · `repo Z–A` | the loaded rows |
| Status | blocked first · ready first | `status blocked first` · `status ready first` | the loaded rows |

- **Sorted by the forge:** the forge returns the rows in that order, so on a capped list Created · oldest first
  really shows the oldest PRs or MRs. Changing between these sorts reloads the list; the rows stay on screen until it
  arrives.
- **Loaded rows:** Repo and Status rearrange the rows already loaded (the Updated · newest first ones) without a
  request; on a capped list the footer says `sorted within the 50 loaded`. Status · blocked first puts conflicts
  and failed pipelines first, then blocked, needs rebase, open threads, needs approval, pipeline or checks must pass,
  checking, ready, draft, merged and closed. Status · ready first reverses the open part (ready, checking, pipeline
  or checks must pass, needs approval, open threads, needs rebase, blocked, failed pipelines, conflicts) and keeps
  draft, merged and closed last. Ties stay most recently updated first.
- Under Created the age column shows when each PR or MR was opened instead of its last update; the preview shows
  both dates and makes the one in the column bold.
- Each list keeps its own sort per forge, saved with its filters; a sort other than Updated · newest first marks the
  list with `*`.

![The sort menu of the Assigned to me list over the list, with Repo and Status marked as sorting the loaded rows](docs/images/sort.png)

### Detail

`enter` opens the PR or MR in four sections:

- **Overview** (`1`): merge status, conflicts and rebase need, pipeline or checks, approvals, threads, changes, a
  "Can't merge: …" summary, and the description as markdown.
- **Discussions** (`2`): every thread with its file and line, resolved or open, with replies; `S` shows system
  notes. Past 100 threads the list says "more in browser".
- **Pipeline** (`3`, **Checks** on GitHub): the stages as cards with their jobs; the cursor starts on the first
  failed job and `enter` opens its log in the browser.
- **Changes** (`4`): the diff. The changed files on the left (`M`/`A`/`D`/`R`, `✎` comments, `+`/`−` lines), the
  selected file's unified diff on the right with old and new line numbers. Lines with review threads show `✎ N ▸`;
  `enter` opens the thread under the line. `s` switches to a side-by-side view, `tab` hides the file list, `y`
  copies a link to the line. A binary image added or changed in the PR or MR is drawn like an image in a comment;
  diffs over 1000 changed lines stay collapsed until `enter`. The diff loads only when you open the section.

![A merge request's Overview: merge status, a failed pipeline, the "Can't merge" line and the description with an image drawn in half blocks](docs/images/detail.png)

![The Changes section: the file list, a unified diff with removed and added lines, and a review thread opened under its line](docs/images/changes.png)

The detail and its changes are cached until `r`, or until a list refresh shows the PR or MR changed. Links in a description show
their text followed by the real target URL.

### PR and MR links in other panes

herdr-forge registers two link handlers: GitLab MR URLs (`https://<host>/<project>/-/merge_requests/<n>`) and GitHub
PR URLs (`https://<host>/<owner>/<repo>/pull/<n>`), with any `/diffs`, `/files`, `#note_…` and the like after them.
Clicking one in any pane opens it in that workspace's herdr-forge tab (opening the tab if needed) and switches your
view there; when the link belongs to the other forge, the tab switches to it first. `esc` goes back to the list.

- Only plain-text URLs work: herdr does not detect OSC 8 hyperlinks.
- A link to a host herdr-forge is not set up for shows `MR is on another GitLab host (<host>)` (or the GitHub
  words) and opens nothing.

## Keys

`?` lists every key in the tab. `ctrl+c` quits from anywhere.

- **List:** `↑` `↓` (`k` `j`) move · `enter` open · `1`-`4` switch list · `f` filters · `/` search · `s` sort ·
  `R` repos · `o` open in the browser (on the capped footer: the full list) · `y` copy URL · `r` refresh · `d`
  switch between GitHub and GitLab (also on the error and "Can't start" screens) · `?` help · `q` close the tab
- **Sort menu:** `↑` `↓` (`k` `j`) field · `←` `→` (`h` `l`) flip the direction · `enter` apply · `esc` cancel
- **Filters:** `↑` `↓` field · `←` `→` pick a state (on the Sort row: change the sort) · `space` toggle it, or on
  a person row open the user picker · type to edit the search (on that row `R`, `q`, `r` are typed) · `R` pick
  repos · `enter` apply · `ctrl+r` reset to the list's preset · `esc` cancel
- **Search box:** type to search title and description · `enter` done · `esc` clear the search and close
- **Repo picker:** type to search · `↑` `↓` move · `space` toggle · `enter` done · `esc` cancel
- **User picker:** type a name or username · `↑` `↓` move · `enter` pick and return to the form (`any` clears the
  field) · `esc` back to the form unchanged
- **Help:** `↑` `↓` (`k` `j`) scroll when the pane is too small · `?`, `esc` or `q` close help
- **Detail:** `1`-`4` section · `o` open the PR or MR in the browser · `y` copy URL · `r` refresh · `esc` back to
  the list · `?` help · `q` close the tab
  - Overview: `↑` `↓` scroll the description · `i` open the marked image
  - Discussions: `↑` `↓` thread (line by line inside a thread taller than the pane) · `enter` thread in the
    browser · `i` open the marked image · `S` system notes
  - Pipeline / Checks: `←` `→` (`h` `l`) stage · `↑` `↓` job · `enter` job log in the browser
  - Changes: `↑` `↓` (`k` `j`) line · `]` `[` next/previous file · `n` `p` next/previous hunk · `tab` hide or show
    the file list · `s` side-by-side or unified · `enter` open or close the line's threads (on a collapsed large
    diff: load it) · `y` copy a link to the line · `o` open the file on the forge's changes page (the thread, when
    one is open) · `i` open the image of a binary file · `2` jumps to Discussions on the open thread

## GitHub and GitLab differences

Both forges have the same lists, filters, pickers and search, and each keeps its own.

![The same tab after d: GitHub pull requests with their checks and review decision](docs/images/github.png)

| | GitHub (`gh`) | GitLab (`glab`) |
|---|---|---|
| Items | pull requests, `#12` | merge requests, `!409` |
| Per state group | newest 30 | newest 50 |
| Approvals | `approved`, `review required` or `changes requested` (GitHub has no "N of M required"); the list shows approvals given, `✓ 1` | `1 of 2 required`, `✓ 1/2` |
| Reviewer filter | review **requested**: a PR leaves the list once that reviewer has reviewed | assigned reviewer |
| Repo search | your repos and your organizations' repos by name; `owner/text` searches one owner | projects you are a member of (`group/project`) |
| User search | any user | active human users, at least 3 characters |
| Discussions | review threads, PR comments and review bodies | MR discussions and system notes |
| Pipeline section | **Checks**: one card per Actions workflow, check app and the commit statuses; `Checks #<run>` when all checks belong to one workflow run | **Pipeline #<id>** with its stages |
| Changes | the PR's files, up to 300; a file GitHub sent no patch for is binary (no lines changed) or too large; `y` links `…/files#diff-…R<line>` | the MR's diffs, up to 300; GitLab's own `too_large`/collapsed files are too large; `y` links `…/diffs#<file>_<old>_<new>` |
| Full list (`o` on the footer) | GitHub's pull request search, for one state, all four, Merged + Closed or Open + Closed | a project's or a person's MR page: one repo, or no repo and at least one person, with one state or all four |

## Images

Images in a description (`![alt](url)`, a linked image, or `<img src alt>`) and in comments are drawn where they
appear, scaled to the column (at most 20 rows in the Overview, 12 in a comment), with their alt text under them as
`▣ alt`. Images inside code blocks stay text.

- **How they are drawn.** When the terminal draws Kitty graphics you see the real picture; otherwise a thumbnail of
  coloured half blocks (`▀`). herdr-forge asks the terminal once at start (for at most a second) and uses half
  blocks until it knows. Inside herdr, the pane answers the Kitty query when herdr's Kitty graphics are on
  (`[terminal] kitty_graphics`, on by default in herdr 0.9.5), and herdr draws the picture on your outer terminal if
  that terminal supports Kitty graphics (kitty, Ghostty; iTerm2 3.6+ should work but is untested).
- **Blank space where a picture should be?** Your outer terminal probably cannot draw what herdr sends. Set
  `images = "halfblocks"` in the [config file](#configuration). `images = "off"` downloads nothing and shows every
  image as a line.
- **Opening one.** `i` opens the marked image (the first on screen, with `· i open` after its alt text): a shown
  image opens full size in your image viewer, any other image opens its link in the browser.
- **Limits.** 10 MiB a download, at most 8000 pixels a side and 40 megapixels, 20 seconds a download, three at a
  time, 20 images per PR or MR (the rest show `(not loaded)`), up to 96 MiB in memory. PNG, JPEG, GIF (first frame),
  WebP, BMP and TIFF; SVG is not drawn. A failed image says why; `r` tries again.

## Privacy and security

- **Read-only.** herdr-forge only queries the forge; it never comments, approves, merges or changes anything.
- **Only `gh` and `glab` talk to the forge**, with your existing login. herdr-forge never reads, asks for or stores a
  token, and the binary makes no network requests of its own.
- **Images come only from the forge.** On GitHub: the forge host itself (attachments) and, for github.com,
  `user-images.githubusercontent.com`, `private-user-images.githubusercontent.com` and `raw.githubusercontent.com`.
  On GitLab: a project's uploads on your GitLab host. In Changes, an image file of the PR or MR itself (GitHub: its
  raw file on the forge host; GitLab: the MR project's file at the MR's head commit, through the repository files API). An image anywhere else is never fetched (no tracking pixels,
  no requests to third parties); it shows `(external image)` and `i` opens it in your browser.
- **PR and MR text is untrusted.** Control characters and escape sequences are removed before anything reaches
  the terminal, so a description cannot change your terminal, write to your clipboard or draw images; links show
  their real target.
- **Local data:** your lists and filters per workspace, and images you opened with `i` (deleted after a day), see
  [Files](#files). Nothing is sent anywhere.
- **Install step:** downloads only this repo's release binary and `checksums.txt` from GitHub over HTTPS and refuses
  a binary whose SHA-256 does not match.

To report a vulnerability, see [SECURITY.md](SECURITY.md).

## Platforms

| | macOS | Linux | Windows 10 1803+ |
|---|---|---|---|
| Release binaries | amd64, arm64 | amd64, arm64 | amd64, arm64 |
| Test suite | runs locally and in CI | runs in Docker and in CI | in CI on `windows-latest`, not yet seen passing |
| Used in a live herdr | yes | not yet | not yet |

Windows needs 1803 or later because the tab and `toggle` talk over a unix socket. When the socket cannot be created
the tab still works, with a `hand-off:` footer warning, but `toggle` and links then open a new tab each time. Reports
from Linux and Windows users are very welcome.

## Troubleshooting

- **The tab does not open, or an action fails.** `herdr plugin log list --plugin herdr-forge` shows each plugin
  command with its output. `No such file or directory (os error 2)` means `bin/herdr-forge` is missing: the build
  step failed (its output is in the same log) or, for a linked plugin, you have not run `go build` yet.
- **The install step fails.** The message says why: no release binary for your platform and no Go, no `curl`/`wget`
  or `sha256sum`/`shasum`, or a checksum mismatch (try again later; if it persists, please open an issue). Install
  what it names, then run `herdr plugin install Ribas160/herdr-forge` again.
- **"Can't reach GitHub" / "not logged in".** Log in from any shell pane with the command the screen shows
  (`gh auth login --hostname <host>` or `glab auth login --hostname <host>`), then press `r`. `gh auth status` and
  `glab auth status` show what the CLIs see.
- **"gh not found" / "glab not found".** The CLI is not on the PATH of the herdr server. Install it, then reopen
  the tab. Plugin commands get the herdr server's PATH, so a CLI installed after herdr started may need a herdr
  restart.
- **"Can't start herdr-forge" naming `config.toml`.** The [config file](#configuration) is not valid TOML or has an
  unknown `driver` or `images` value. Fix it, then reopen the tab.
- **The wrong GitLab host.** Set `[gitlab] host` in the config file; herdr-forge does not guess hosts from links.
- **Images stay blank.** Set `images = "halfblocks"`, see [Images](#images).
- **`y` copies nothing.** Your terminal does not accept OSC 52 clipboard writes, or has them turned off.

## Files

The config file is described in [Configuration](#configuration). State lives in herdr's plugin state directory
(`$HERDR_PLUGIN_STATE_DIR`: `~/.local/state/herdr/plugins/herdr-forge`, on Windows
`%LOCALAPPDATA%\herdr\plugins\herdr-forge`; outside herdr `~/.config/herdr-forge`):

- `workspaces/<name>-<hash>.json`: one per herdr workspace, named after its label, with the forge last switched to
  and, per forge, the active list and each list's filters. A new workspace starts from `state.json`; a renamed
  workspace starts over. A corrupt file is reported in the footer and replaced on the next change.
- `state.json`: the state outside herdr and the starting state for new workspaces.
- `images/<hash>.<format>`: images opened with `i`, for your image viewer; removed after a day.
- `ws-<hash>.sock` and `ws-<hash>.sock.lock`: the running tab of a workspace listens here so `toggle` and links find
  it.

## Command line

The manifest runs the binary from the plugin root; you rarely need it by hand.

```text
usage: herdr-forge [--driver github|gitlab] [--host HOST] [--demo] [--version] [command]

commands:
  run             open the pull/merge request browser (default)
  toggle          focus this workspace's browser or open one here
  open-url [URL]  open a pull or merge request URL ($HERDR_PLUGIN_CLICKED_URL wins over URL)

flags:
  --driver NAME   driver to start with: github or gitlab (default: the one this workspace
                  last switched to, else driver in the plugin's config.toml, else github)
  --host HOST     host for the starting driver (default: [github] / [gitlab] host in
                  config.toml, else $GH_HOST or github.com for gh, glab config get host for glab)
  --demo          run with built-in sample data (starts on GitLab; no gh, glab, herdr or network)
  --version       print the version and exit
```

## Limits

- One host per forge, `https` only.
- No pagination: the first 50 MRs (GitLab) or 30 PRs (GitHub) per state group in the list's sort (Repo and
  Status sort only those), at most 50 repos in a filter, the first 100 threads of a PR or MR (GitHub: the first
  100 review threads, comments and reviews) and 100 jobs per stage.
- Changes: the first 300 changed files (a yellow line says when there are more; `o` opens the full diff), lines
  longer than 1000 characters are cut, and a file over 1000 changed lines stays collapsed until `enter`. Diffs the
  forge itself leaves out (too large) only open in the browser.
- The full list opens only for filters the forge has one page for.
- GitHub cannot say how many approvals a PR needs, only whether it still needs one.
- One tab per workspace. A tab moved to another workspace keeps answering for the workspace it started in until it
  is reopened.

## Development

```sh
go build -o bin/herdr-forge ./cmd/herdr-forge
go test ./...
go vet ./...
gofmt -l .                                                                        # must print nothing
docker run --rm -v "$PWD":/src:ro -w /src golang:1.27 go test -count=1 ./...      # the suite on Linux
GOOS=windows GOARCH=amd64 go vet ./...
go test ./internal/ui -run Golden -update   # rewrite UI golden files after an intended change
go test ./internal/gitlab -update           # rewrite generated GraphQL documents and parsed fixtures
go test ./internal/github -update           # the same for the GitHub provider
```

UI tests compare rendered screens at 140×40 with golden files in `internal/ui/testdata/`; review the diff of any
rewritten golden. Provider tests run against recorded, scrubbed responses in `internal/gitlab/testdata/` and
`internal/github/testdata/`; no test talks to a real GitHub, GitLab or herdr. `cmd/herdr-forge/install_script_test.go`
runs `scripts/install.sh` against a fake release.

Layout:

- `cmd/herdr-forge/`: flags, subcommands, the forge registry and wiring; `manifest_test.go` checks
  `herdr-plugin.toml`
- `internal/forge/`: provider-neutral types, the `Provider` interface and error kinds
- `internal/github/`, `internal/gitlab/`: the providers (CLI runner, GraphQL documents, mapping, URL parsing)
- `internal/demo/`: the made-up data behind `--demo`
- `internal/ui/`: the Bubble Tea UI; `docs/design/states.md` documents every screen
- `internal/images/`: image references, limited downloads, decoding, half-block and Kitty rendering
- `internal/filter/`, `internal/config/`, `internal/store/`, `internal/theme/`, `internal/herdr/`: lists and filters,
  the config file, saved state, colours and the herdr CLI and socket
- `scripts/`: the install step and the release build

[CLAUDE.md](CLAUDE.md) has the detailed architecture notes and the release process.

### Recording the demo

`herdr-forge --demo` runs the real UI over the made-up data in `internal/demo/`, outside herdr: it never runs
`gh`, `glab` or `herdr`, makes no network requests, saves no state and opens nothing in the browser. The GIF at
the top and the screenshots in `docs/images/` are recorded from it with [VHS](https://github.com/charmbracelet/vhs)
(which needs `ttyd` and `ffmpeg`); from the repo root:

```sh
vhs docs/demo.tape
```

The tape builds the binary to `/tmp/herdr-forge-demo` first. Use made-up data only, also in new fixtures.

## Contributing

Issues and pull requests are welcome; see [CONTRIBUTING.md](CONTRIBUTING.md). Changes are listed in
[CHANGELOG.md](CHANGELOG.md).

## License

[MIT](LICENSE)
