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
- Merge status (list, right column): `ready to merge` green · `✗ conflicts` red · `needs rebase` / `pipeline must pass` / `needs approval` / `open threads` yellow · `checking…` dim · `draft` dim · `merged` mauve · `closed` dim
- Approvals `✓ 0/1`, comments `✎ 11`

## 1. List (default)

```
GitLab MRs   gitlab.example.com · @alice                          ↻ updated 12s ago · every 60s
[1 Assigned to me 5]  2 Review requested 3   3 Authored by me 4   4 Custom 3
state open, draft   repos all repos   assignee @alice   reviewer any            f filters   R repos
────────────────────────────────────────────────────────────────────────────────────────────────
● !412  feat: add stock filter to product search (SHOP-1182)         ✓ passed   2h  │ preview
        shop · @alice · feature/SHOP-1182-stock-…            ✓ 2/2  ✎ 6   ready to merge │
● !409  fix: refresh cart totals after promo code removal (SHOP-877) ✗ failed   1d  │
        cart · @alice · fix/SHOP-877-promo-totals            ✓ 0/1  ✎ 11     ✗ conflicts │
…
showing 50 of 132 · o opens the full list in GitLab        (only when the list is capped)
↑↓ move · enter open · 1-4 list · f filters · R repos · o browser · y copy url · r refresh · ? help · q close
```

- Rows: two lines; selected row has selection background and bold title. Line 2 = `<repo without top group> · <author> · <source branch>` (truncated with …), approvals, comments, merge status.
- Tab labels: `1 Assigned to me`, `2 Review requested`, `3 Authored by me`, `4 Custom`; count after the label (`–` for Custom without scope).
- Summary line keys: `state`, `repos`, then the tab's people fields (`assignee`, `reviewer`, and `author` on Authored).
- Preview (right, 400 px ≈ 50 cols): `!409  ● open`, bold title (wraps), repo, `branch → target`, then grid:
  `Pipeline` `✗ failed at test · 6m 41s` · `Merge` `✗ conflicts with master` · `Approvals` `0 of 1 · waiting for @bob` · `Threads` `3 of 7 resolved` · `Changes` `+92 −18 · 4 files` · `Updated` `1 day ago by @bob`; description excerpt (subtext); bottom `enter open · o browser · y copy url` (blue).

## 2. Filter form (`f`)

Overlay over the list, dim backdrop, blue border, title on the border `Filters · Assigned to me`.

```
▸ State     [x] Open  [x] Draft  [ ] Merged  [ ] Closed
            Pick at least one state                        (red, only when none checked)
  Repos     all repos                                 R pick
  Assignee  @alice                                    set by tab
  Reviewer  any
─────
enter apply   esc cancel   ctrl+r reset
```
Hints: `↑↓ field · ←→ state · space toggle · enter apply · R pick repos · ctrl+r reset · esc cancel`

`←→` picks the state option that `space` toggles. People fields other than the tab's own are typed in place (`@` optional, backspace deletes); on them `R`, `q`, `r` are typed, not keys.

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
Hints: `1-3 section · ↑↓ scroll · o browser · y copy url · r refresh · esc back`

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
Hints: `1-3 section · ↑↓ thread · enter thread in browser · S system notes · o browser · esc back`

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

## 7. Opened from MR link

Detail view plus a first line: `↩ opened from a link in pane 1 claude · esc back to list` (`esc back to list` blue).

## 8. Loading

Header status `⠹ loading…` (blue). Body: `⠹ Loading merge requests · Assigned to me · open, draft · all repos` + 6 skeleton rows (selection-coloured bars).

## 9. Empty

Centered: `No merge requests` (bold) / `Nothing in Review requested is merged in all repos.` (dim) / `f change filters · 1-4 other lists` (blue).

## 10. Custom without scope

Centered: `Custom needs a scope` / `Pick at least one repo, or set an assignee or reviewer.` / `R pick repos · f filters`. Tab count shows `–`.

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

- glab missing: same box as 12, title `glab not found`, text `herdr-forge talks to GitLab through the glab CLI.`, command `brew install glab`. When glab is missing at startup and no `--host` is given, the host cannot be resolved: the setup box `Can't start herdr-forge` reads `glab not found: herdr-forge talks to GitLab through the glab CLI. Install it from any shell pane (brew install glab), then reopen this tab` / `press any key to close`.
- Full list without a single GitLab page (several repos, no repo and no person, or a mix of states other than all four): `o`/`y` on the capped footer do nothing but set the status line `No single GitLab page shows this filter (several repos or a mix of states)` (default colour).
- Tab counts that fail to load keep the list: the other tabs show no count and the status line reads `tab counts unavailable: <error>` (red, like other partial results).
- User not found (Custom): empty-state layout, `User @x not found` / `Check the people in the Custom filters.` / `f change filters · 1-4 other lists`; no auto-refresh until `r` or a filter change.
- Repo not found: empty-state line `acme/x: not found or no access` under the summary (red, several repos joined with `, `).
- Other first-load failures: same box as 12; timeout/network: title `Can't reach GitLab`, the error, `Check the connection, then press r here.`; anything else: title `Can't load merge requests`, the error, `Press r to retry.`. Header status `✗ load failed`.
- Loading skeleton: 6 rows of two selection-coloured bars (second indented), a blank line between rows.
- Foreign-host link: status line `MR is on another GitLab host (<host>)`.
- Link that is not a merge request of the host (malformed, no host, other path): red status line `MR link not recognised: <url>`.
- Help (`?`): overlay titled `Keys`, two columns (List + Detail, Filters + Repo picker), then a blank line and `? or esc closes help` (blue); hints `esc close help`. When the box is wider than the pane the sections stack into one column (lines that still do not fit end in `…`). When it is taller than the pane minus the footer row, the keys scroll with `↑↓` (`k` `j`) and a dim line above the close text counts the rest, `↑ N more lines · ↓ N more lines` (zero parts left out); the close text stays visible and the hints read `↑↓ scroll · esc close help`. Help always opens at the top.
- Small panes: overlays (help, filter form, repo picker) narrow to the pane, with one column of padding instead of two below 70 columns; the setup screen wraps its text like the error boxes. No frame is ever taller than the pane. Several startup warnings share the one status line, joined with ` · `.
- Opened from a link: the pane in the breadcrumb is the clicked pane's id plus its agent when herdr reports one (`w1:p1 claude`); without context the line reads `↩ opened from a link · esc back to list`. A link closes help, the filter form and the repo picker; the detail header shows no state label until the detail loads when the MR is not in the list.
