# herdr-forge UI states

Source: approved interactive design (private), 12 states.
This file is the in-repo source of truth for texts, layout and colours. Golden tests cover every state below.

## Palette (catppuccin mocha, herdr default)

| Token | Hex | Use |
|---|---|---|
| panel | `#1e1e2e` | pane background |
| sidebar/mantle | `#181825` | herdr chrome (not drawn by us) |
| selection | `#313244` | selected row, active tab, focused field |
| border | `#45475a` | boxes, stage cards |
| text | `#cdd6f4` | primary text |
| subtext | `#a6adc8` | inactive tabs, descriptions |
| dim | `#9399b2` | secondary text, hints (4.5:1 on panel) |
| accent/blue | `#89b4fa` | title, active tab, actionable hints, links |
| green | `#a6e3a1` | open, passed, ready, checked boxes |
| red | `#f38ba8` | closed, failed, conflicts, errors |
| yellow | `#f9e2af` | pending, needs rebase/approval, open threads |
| peach | `#fab387` | draft, inline code, commands |
| mauve | `#cba6f7` | merged, markdown headings |
| teal | `#94e2d5` | labels |
| error banner bg | `#3b2533` | refresh-failed banner, "Can't merge" box |

## Glyphs

- State: `●` open (green) · `◐` draft (peach) · `◆` merged (mauve) · `○` closed (red)
- Pipeline: `✓ passed` green · `✗ failed` red · `● running` blue · `○ pending` yellow · `⊘ canceled` dim · `– no CI` dim
- Merge status (list, right column): `ready to merge` green · `✗ conflicts` red · `needs rebase` / `pipeline must pass` (GitHub `checks must pass`) / `needs approval` / `open threads` yellow · `checking…` dim · `draft` dim · `merged` mauve · `closed` dim
- Image `▣` (dim; accent on the marked image)
- Approvals `✓ 0/1` (GitHub, without required counts: `✓ 0`, the approvals given; yellow while a review is required, green when approved), comments `✎ 11`

## Drivers (GitHub / GitLab)

Every screen below is drawn with the active driver's words, from its `Terms`: GitLab `GitLab` / `MR` / `MRs` /
`merge requests` / `!409` / `glab` / `Pipeline`; GitHub `GitHub` / `PR` / `PRs` / `pull requests` / `#12` / `gh` /
`Checks`. The examples use GitLab. Header line 1 reads `GitHub PRs   github.com · @alice` on GitHub.

- Switch key `d` (list, its empty/blocked/error states, and the setup screen; not in the detail or while an overlay or
  the search box is open) switches to the other driver in place: the herdr tab is renamed to the driver's name
  (`GitHub` / `GitLab`), requests in flight are dropped, overlays, the search box, the detail and the detail cache
  close, and the list reloads (viewer, then list) with that driver's own saved tab, filters and search. The footer
  hint names the target: `… r refresh · ? help · d GitHub · q close` on the list, `r retry · d GitHub · q close` on
  an error box. It is shown only when there are two drivers and no global setup error. Help lists it as
  `d  switch provider` in the List section, after `r refresh`.
- A failed tab rename or a failed save of the remembered driver shows `tab: <error>` / `state: <error>` in the red
  status line; the switch still happens.
- Setup screen of a driver that cannot start (no GitLab host, glab missing): the close line reads
  `press d for GitHub · any other key to close`; `d` switches, any other key closes. A global setup error (the
  config file) keeps `press any key to close` and has no switch.
- Links go to the driver whose host and URL shape accept them, the active driver first; another driver is switched
  to first (as with `d`, also from the setup screen).
- GitHub texts: the third detail section is `3 Checks`; the pipeline header is `Checks · ● running · <branch> @ <sha> ·
  started 20m ago` when the checks come from several workflow runs (no ID) and `Checks #<run>` for one run; the
  Overview/preview field is `Checks`; `No checks`; the banner says `failed checks` / `checks must pass`. Approvals
  (preview, Overview, banner) read `review required` / `changes requested` / `approved` / `none required` instead of
  `N of M`, with the same `· waiting for @x` / `· @x pending` tails.

## 1. List (default)

```
GitLab MRs   gitlab.example.com · @alice                          ↻ updated 12s ago · every 60s
[1 Assigned to me 5]  2 Review requested* 3   3 Authored by me 4   4 Custom* 3
state open, draft   repos all repos   assignee @alice   reviewer any   author any       f filters   / search   R repos
────────────────────────────────────────────────────────────────────────────────────────────────
● !412  feat: add stock filter to product search (SHOP-1182)         ✓ passed   2h  │ preview
        shop · @alice · feature/SHOP-1182-stock-…            ✓ 2/2  ✎ 6   ready to merge │
● !409  fix: refresh cart totals after promo code removal (SHOP-877) ✗ failed   1d  │
        cart · @alice · fix/SHOP-877-promo-totals            ✓ 0/1  ✎ 11     ✗ conflicts │
…
showing 50 of 132 · o opens the full list in GitLab        (only when the list is capped)
↑↓ move · enter open · 1-4 list · f filters · / search · R repos · o browser · y copy url · r refresh · ? help · q close
```

- Rows: two lines; selected row has selection background and bold title. Line 2 = `<repo without top group> · <author> · <source branch>` (truncated with …), approvals, comments, merge status.
- Tab labels: `1 Assigned to me`, `2 Review requested`, `3 Authored by me`, `4 Custom`; count after the label (`–` for a tab whose filter has no scope). The labels name presets: tab 1 starts with assignee = you, tab 2 with reviewer = you, tab 3 with author = you, tab 4 with no person; every field stays editable.
- Modified marker: a tab whose saved filter differs from its preset (states, repos, any person, search) shows `*` (dim; on the selection background when active) right after its label, before the count: `2 Review requested* 3`. `ctrl+r` + `enter` in the filter form removes it.
- Summary line keys: `state`, `repos`, `assignee`, `reviewer`, `author` (every tab; `any` when empty), then `search “text”` only when a search is set. Right side: `f filters   / search   R repos`.
- Preview (right, 400 px ≈ 50 cols): `!409  ● open`, bold title (wraps), repo, `branch → target`, then grid:
  `Pipeline` `✗ failed at test · 6m 41s` · `Merge` `✗ conflicts with master` · `Approvals` `0 of 1 · waiting for @bob` · `Threads` `3 of 7 resolved` · `Changes` `+92 −18 · 4 files` · `Updated` `1 day ago by @bob`; description excerpt (subtext); bottom `enter open · o browser · y copy url` (blue).

## 2. Filter form (`f`)

Overlay over the list, dim backdrop, blue border, title on the border `Filters · Assigned to me`.

```
▸ State     [x] Open  [x] Draft  [ ] Merged  [ ] Closed
            Pick at least one state                        (red, only when none checked)
  Repos     all repos                                 R pick
  Assignee  @alice
  Reviewer  any
  Author    any
  Search    none
─────
enter apply   esc cancel   ctrl+r reset
```
Hints: `↑↓ field · ←→ state · space toggle · enter apply · R pick repos · ctrl+r reset · esc cancel`; on a person row `space pick person` replaces `space toggle`.

`←→` picks the state option that `space` toggles. Every tab shows all three people and the search; none is locked. A person row shows `@username`, or `any` (no filter); the focused one adds `space pick` (blue key, dim word) in the column of `R pick`, and `space` there opens the user picker (3b). Letters on a person row do nothing (`R` still picks repos). `Search` is the only text field: it takes spaces, holds at most 100 characters, shows `none` when empty and `“text”` when set; focused, it shows its raw text and a `█` cursor (`…` in front when longer than the row), and `R`, `q`, `r` are typed there. The applied search is trimmed. `ctrl+r` resets the draft to the tab's preset (applied on `enter`).

## 2b. Search (`/`)

Replaces the summary line while open (the rest of the list stays):

```
search fix cart█
```
`search ` dim, text default colour, cursor blue; a text wider than the pane keeps its end with `…` in front. Hints: `type search title and description · enter done · esc clear`.

The box opens with the tab's current search. Typing applies it 300 ms after the last key (the list reloads, the summary shows it once the box closes); `enter` applies at once and closes; `esc` clears the search and closes. Spaces are typed; every other key, also `q`, `1`-`4`, `f`, `R`, `?`, is text. A search applies to the active tab only, is saved with its filter and counts for the other tabs' badges. It matches the title and description on the server; a search alone is not a scope.

## 3. Repo picker (`R`)

Overlay, title `Repos · Assigned to me`.

```
search sho█
SELECTED
[x] acme/cart
MATCHES FOR “sho” · your projects
[ ] acme/shop                                 (cursor row highlighted)
[ ] acme/shop-admin
Nothing selected = all repos
─────
enter done   esc cancel
```
Hints: `type search · ↑↓ move · space toggle · enter done · esc cancel`

Search runs 250 ms after the last key; a blank search lists `YOUR PROJECTS`. `SELECTED` is hidden when empty and selected repos are not repeated under the matches. Other lines: `searching…` (after the matches header), `No projects match “x”` (dim), `Search failed: <error>` (red). At 50 selected repos `space` on a match shows `A filter holds at most 50 repos · unselect one first` (yellow) in place of the note. From the filter form, `enter` returns the selection to the form; from the list it applies at once.

## 3b. User picker (`space` on a person row of the filter form)

Overlay over the filter form, title `<Role> · <tab>` (`Reviewer · Custom`).

```
search bo█
( ) any
( ) @alice · you
(•) @carol                                    (the person in the field, when it is not you)
MATCHES FOR “bo”
( ) @bob · Bob Stone                          (cursor row highlighted)
( ) @bobby · Bobby Lane
Type a name or username · any = no filter
─────
enter pick   esc cancel
```
Hints: `type search · ↑↓ move · enter pick · esc cancel`

One person per field. `any` and you (`@me · you`) are always on top, then the field's current person when it is someone else; `(•)` (green) marks the field's current value, `( )` (dim) the rest, and the cursor starts on it. Typing searches people by name or username 250 ms after the last key (spaces are typed; the text is trimmed); a blank search shows only the pinned rows and sends nothing. Results read `@username · Display Name`, the name dim, and are listed as the provider returns them (at most 20). Other lines, under `MATCHES FOR “x”`: `searching…` (after the header), `No users match “x”` (dim), `Search failed: <error>` (red). `enter` puts the row's person into the form's field (`any` clears it) and returns to the form; nothing is saved until the form is applied. `esc` returns to the form unchanged. Every other key, also `q`, `R`, `?`, `1`-`4`, is text. GitLab finds nobody for fewer than 3 characters, so short text shows `No users match`.

## 4–6. Detail (`enter`)

Header (all sections):
```
● open  !409  fix: refresh cart totals after promo code removal (SHOP-877)          updated 1d ago
acme/cart · fix/SHOP-877-promo-totals → master · by @alice · opened 2d ago
assignee @alice · reviewer @bob pending · labels bug cart
[1 Overview]  2 Discussions 4 open   3 Pipeline ✗ failed
```
The header line 3 appears once the detail is loaded (`assignee none` when unassigned, `assignees`/`reviewers` for several, labels in teal, left out when there are none). Until then the body shows `⠹ Loading !409 · acme/cart`; a failed first load shows `✗ Can't load !409` (red), the error and `r retry · esc back` inside the pane; a failed `r` keeps the data and shows `Can't refresh !409: <error>` in the status line, while `r` runs the header right side shows `⠹ refreshing…`. An empty description shows `No description` (dim). With the detail cached, the list preview adds `✗ failed at <stage> · <duration>` and a description excerpt; `at <stage>` appears only while the pipeline status is failed, the cached pipeline is ignored when the list reports another status, and a list refresh that shows a newer update or another pipeline status drops the cached detail. A detail opened from a link with a cached copy shows that copy at once and refetches it, with `⠹ refreshing…` in the header. Description links render as the link text followed by the target URL (accent, underlined), never as OSC 8 hyperlinks.

4. Overview — left `STATUS` grid, right `DESCRIPTION` (markdown: `## headings` mauve bold, inline code peach, `[x]` green):
```
Merge      ✗ conflicts with master
           diverged from master · rebase locally or in GitLab
Pipeline   ✗ failed at test · phpunit · 6m 41s
           press 3 for the jobs
Approvals  0 of 1 required · @bob pending
Threads    3 of 7 resolved · 4 open
           press 2 for the threads
Changes    +92 −18 · 4 files · 5 commits
Can't merge: conflicts, 1 approval missing   (red on banner bg)
```
The banner lists draft, conflicts, needs rebase and missing approvals whenever they apply; a failed pipeline (`failed pipeline` / `pipeline must pass`) and open threads (`N open threads`) only when GitLab's merge status names them, since a project may not require them. Merged, closed and ready MRs show no banner.
Hints: `1-3 section · ↑↓ scroll · o browser · y copy url · r refresh · esc back`; with images in the description `1-3 section · ↑↓ scroll · i image · o browser · y copy url · r refresh · esc back`.

Image block (description and comments), in place of the image's markdown; text around it keeps its markdown:
```
▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀        (the picture: Kitty graphics, else half blocks in the picture's colours)
▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀
▣ Cart totals after removal · i open   (caption: ▣ dim, alt text subtext, the rest dim)
```
The picture fits the column and at most 20 rows in the Overview (fewer when the pane is shorter, so picture and caption fit), 12 rows and 80 columns in a comment, keeping its aspect ratio and never enlarged; a blank line separates it from the description text around it. Half blocks: `▀` with the upper pixel as foreground and the lower as background; transparent pixels show the background (the selection colour in the selected thread). Kitty graphics: the cells hold Unicode placeholders (U+10EEEE) whose 256-colour foreground is the image id (16–255). The alt text falls back to `image` and is cut with `…` to fit. The marked image — the first one with a line on screen in the description, or in the selected thread — gets an accent `▣` and ` · i open`; `i` opens it. Caption texts by state (dim, after the alt text):
- loading: `▣ Cart totals · loading image…`
- failed: `▣ Cart totals · can't load image: <error>` (`unsupported image format`, `image too large`, the CLI's error)
- not loaded (past 20 images per PR/MR, `images = "off"`, or pushed out of the cache): `▣ Cart totals (not loaded)`
- another host, never fetched: `▣ badge (external image)`
- on the forge but not downloadable: `▣ chart (opens in the browser)`
- `data:`, `file:`, relative path: `▣ inline (not shown)`

`i` on a shown picture writes it to the state dir and opens it in the system image viewer: status `opened the image` (default colour) or `Can't open the image: <error>` (red). On any other image it opens the link in the browser like `o` (`opened in the browser`); an image without a usable link sets `This image has no link to open` (red). With no image on screen: `No image on screen`. The list preview's description excerpt shows an image as `▣ alt`.

5. Discussions:
```
7 threads · 4 open · 3 resolved · 4 system notes hidden (S shows them)
○ open · src/Cart/PromoCodeService.php:88            (selected thread: selection bg)
@bob · 1d ago
This runs inside the transaction. …
    ↳ @alice · 1d ago
    Good catch, moving it after commit.
✓ resolved · general
…
↓ 4 more threads
```
A selected thread taller than the area is shown alone, clipped to the area minus the footer; `↑` `↓` scroll it line by line before moving to the previous or next thread (moving up enters a tall thread at its end). Its footer (dim) counts what is hidden: `↑ 12 more lines · ↓ 40 more lines · ↓ 6 more threads · more in browser` (zero parts left out).
Hints: `1-3 section · ↑↓ thread · enter thread in browser · S system notes · o browser · esc back`; when the selected thread has images `1-3 section · ↑↓ thread · enter thread in browser · i image · S system notes · o browser · esc back`. Images in a comment are image blocks (see 4) at the comment's indent, without blank lines around them.

6. Pipeline:
```
Pipeline #20517 · ✗ failed · 6m 41s · fix/SHOP-877-promo-totals @ 9e4b7d2 · started 1d ago by @alice
┌ build ✓ ──────────┐ ┌ test ✗ ───────────┐ ┌ deploy ⊘ ─────────┐
│ ✓ composer-install 48s │ ▸ ✗ phpunit 3m 10s │ ⊘ deploy-staging skipped │
│ ✓ docker-build 1m 52s  │   ✓ phpstan 1m 05s │                          │
│                        │   ✓ phpcs 22s      │                          │
phpunit failed after 3m 10s · enter opens the job log in the browser
```
Failed stage card has a red border; selected job row has selection bg.
The cursor starts on the first failed job. Every card keeps the 2-column `▸` marker space, the selected stage's name is blue bold, and a job without a duration shows its status word (`skipped`, `pending`). The info line follows the cursor: `<job> failed after` / `passed in` / `running for` / `canceled after <duration>`. A stage longer than the pane shows `↓ 12 more` / `↑ 3 more` (dim) in its bottom border; when the cards do not fit side by side a dim line `← 2 more stages … 3 more stages →` sits under them. Other texts: `No pipeline` (dim, no pipeline at all), `No jobs` (pipeline without stages), `no jobs` inside an empty stage card and `<stage> has no jobs` as its info line.
Hints: `1-3 section · ←→ stage · ↑↓ job · enter job log in browser · r refresh · esc back`

## 7. Opened from a PR/MR link

Detail view plus a first line: `↩ opened from a link in pane 1 claude · esc back to list` (`esc back to list` blue).

## 8. Loading

Header status `⠹ loading…` (blue). Body: `⠹ Loading merge requests · Assigned to me · open, draft · all repos` + 6 skeleton rows (selection-coloured bars).

## 9. Empty

Centered: `No merge requests` (bold) / `Nothing in Review requested is merged in all repos.` (dim) / `f change filters · 1-4 other lists` (blue). With a search the text ends `… in all repos and matches “cart”.`

## 10. Filter without scope

Any tab with no repo and no person (Custom by default, or a preset tab whose own person was cleared; a search alone does not count): centered `Needs a scope` / `Pick at least one repo, or set an assignee, reviewer or author.` / `R pick repos · f filters`. Tab count shows `–`.

## 11. Refresh failed

Header status `✗ refresh failed · data from 3m ago` (red). Red banner under the divider:
`✗ Refresh failed: glab api graphql timed out after 15s. Showing the list from 3 min ago.` + right `r retry`. List stays.

## 12. Not logged in

Header status `✗ not logged in`. Centered red-bordered box:
```
Can't reach GitLab
glab is not logged in to gitlab.example.com (401 Unauthorized).
Log in from any shell pane, then press r here:
glab auth login --hostname gitlab.example.com       (peach)
```
Hints: `r retry · q close`

## Added after review (not drawn on the design page, same style)

- glab missing: same box as 12, title `glab not found`, text `herdr-forge talks to GitLab through the glab CLI.`, command `brew install glab` (GitHub: `gh not found`, `herdr-forge talks to GitHub through the gh CLI.`, `brew install gh`, login command `gh auth login --hostname github.com`). When glab is missing at startup and no GitLab host is configured, the host cannot be resolved: the setup box `Can't start herdr-forge` reads `glab not found: herdr-forge talks to GitLab through the glab CLI. Install it from any shell pane (brew install glab), then reopen this tab` / `press d for GitHub · any other key to close`. With glab present but no host: `no GitLab host: pass --host HOST, set host under [gitlab] in the plugin's config.toml, or set glab's default host with glab config set host HOST --global`.
- Config file errors (global setup screen, no switch): `<path>: unknown driver "x", use github or gitlab`, `<path>: unknown images value "x", use auto, halfblocks, off`, `parse <path>: <toml error>`, `read <path>: <error>`; unknown keys only add `config: config.toml: unknown key <key>` to the red startup status line.
- Full list without a single GitLab page (several repos, no repo and no person, or a mix of states other than all four): `o`/`y` on the capped footer do nothing but set the status line `No single GitLab page shows this filter (several repos or a mix of states)` (default colour).
- Tab counts that fail to load keep the list: the other tabs show no count and the status line reads `tab counts unavailable: <error>` (red, like other partial results).
- User not found: empty-state layout, `User @x not found` / `Check the people in the Custom filters.` / `f change filters · 1-4 other lists`; no auto-refresh until `r` or a filter change.
- Repo not found: empty-state line `acme/x: not found or no access` under the summary (red, several repos joined with `, `).
- Other first-load failures: same box as 12; timeout/network: title `Can't reach GitLab`, the error, `Check the connection, then press r here.`; anything else: title `Can't load merge requests`, the error, `Press r to retry.`. Header status `✗ load failed`.
- Loading skeleton: 6 rows of two selection-coloured bars (second indented), a blank line between rows.
- Foreign-host link: status line `MR is on another GitLab host (<host>)`.
- herdr tab setup: at startup the browser renames its herdr tab to the active driver's name (`GitHub` or `GitLab`) and, when `toggle` or a link opened it, focuses that tab. A failure only adds the startup warning `tab: <error>` to the red status line; the browser keeps running.
- herdr workspace: each workspace's browser keeps its own state, keyed by the workspace's label. When the browser cannot resolve its workspace or the label, the startup warning `workspace: <error>` joins the red status line and the browser keeps running (on the legacy shared state, or a state keyed by the workspace id).
- Link that no driver accepts: on a driver's own host (other path) red status line `<Noun> link not recognised: <url>` with that driver's noun (`PR link not recognised: …` for github.com); malformed or without a host, the active driver's `MR link not recognised: <url>`; on no driver's host `MR is on another GitLab host (<host>)` (the active driver's words).
- Help (`?`): overlay titled `Keys`, two columns (List + Detail, Filters + Search + Repo picker + User picker), then a blank line and `? or esc closes help` (blue); hints `esc close help`. When the box is wider than the pane the sections stack into one column (lines that still do not fit end in `…`). When it is taller than the pane minus the footer row, the keys scroll with `↑↓` (`k` `j`) and a dim line above the close text counts the rest, `↑ N more lines · ↓ N more lines` (zero parts left out); the close text stays visible and the hints read `↑↓ scroll · esc close help`. Help always opens at the top.
- Demo mode (`herdr-forge --demo`): every screen as above over made-up data (`internal/demo`), starting on GitLab, half-block images, mocha colours, no tab rename or saved state. Anything that would leave the tab (`o`, `enter` on a thread or job, `i` on an image) only sets the red status line `Can't open the browser: demo mode opens nothing` (`Can't open the image: …` for `i`).
- Small panes: overlays (help, filter form, repo picker, user picker) narrow to the pane, with one column of padding instead of two below 70 columns; the setup screen wraps its text like the error boxes. No frame is ever taller than the pane. Several startup warnings share the one status line, joined with ` · `.
- Opened from a link: the pane in the breadcrumb is the clicked pane's id plus its agent when herdr reports one (`w1:p1 claude`); without context the line reads `↩ opened from a link · esc back to list`. A link closes help, the filter form and both pickers; the detail header shows no state label until the detail loads when the MR is not in the list.
