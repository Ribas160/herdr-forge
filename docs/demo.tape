# The README's demo GIF and screenshots, recorded from `herdr-forge --demo` (made-up data, no forge, no network).
# Re-record from the repo root with: vhs docs/demo.tape
# Needs vhs (with ttyd and ffmpeg) and Go; writes docs/demo.gif and docs/images/{filters,sort,detail,changes,github}.png.
# The screenshots shrink to about a third as 64-colour PNGs, with no visible change:
#   for f in docs/images/*.png; do ffmpeg -v error -y -i "$f" -vf "split[a][b];[a]palettegen=max_colors=64[p];[b][p]paletteuse=dither=none" "$f.tmp.png" && mv "$f.tmp.png" "$f"; done

Output docs/demo.gif

Require go

Set Shell "bash"
Set FontFamily "Menlo"
Set FontSize 14
Set Width 1400
Set Height 780
Set Padding 16
Set Theme "Catppuccin Mocha"
Set TypingSpeed 120ms
Set Framerate 12
Set WaitTimeout 30s

Hide
Type "go build -o /tmp/herdr-forge-demo ./cmd/herdr-forge && clear && /tmp/herdr-forge-demo --demo"
Enter
Wait+Screen /Assigned to me/
Sleep 500ms
Show

# The GitLab list, the preview follows the selection
Sleep 2s
Down
Sleep 800ms
Down
Sleep 800ms
Up 2
Sleep 600ms

# The other preset lists
Type "2"
Sleep 1.3s
Type "3"
Sleep 1.3s
Type "1"
Sleep 900ms

# Filters: add Merged, pick a reviewer from the user picker, apply
Type "f"
Sleep 1s
Right 2
Sleep 400ms
Space
Sleep 800ms
Down 3
Sleep 600ms
Space
Sleep 600ms
Type "bob"
Sleep 1s
Down 2
Sleep 700ms
Enter
Sleep 1s
Screenshot docs/images/filters.png
Enter
Sleep 1.8s

# Search titles and descriptions, then clear it
Type "/"
Sleep 400ms
Type "cart"
Sleep 1.5s
Escape
Sleep 1s

# Sort by status (loaded rows, no request; flip to ready first and back), then back to Updated · newest first;
# the selection stays on the same MR
Type "s"
Sleep 800ms
Down 3
Sleep 700ms
Right
Sleep 700ms
Left
Sleep 600ms
Screenshot docs/images/sort.png
Enter
Sleep 1.8s
Type "s"
Sleep 500ms
Up 3
Sleep 500ms
Enter
Sleep 1s

# The MR: overview with its image, discussions with system notes, the pipeline's failed job, the diff
Enter
Sleep 2.5s
Screenshot docs/images/detail.png
Type "2"
Sleep 1.2s
Down
Sleep 600ms
Down
Sleep 600ms
Type "S"
Sleep 1.2s
Type "3"
Sleep 1.2s
Down
Sleep 700ms
Up
Sleep 1s

# Changes: the line with a thread, the thread inline, side by side, the image added in the MR
Type "4"
Sleep 1.2s
Down@60ms 13
Sleep 700ms
Enter
Sleep 1.8s
Screenshot docs/images/changes.png
Type "s"
Sleep 1.5s
Type "s"
Type "["
Sleep 1.8s
Escape
Sleep 1s

# Switch the tab to GitHub
Type "d"
Sleep 2.5s
Screenshot docs/images/github.png
Type "?"
Sleep 2.2s
Escape
Sleep 600ms
Type "q"
Sleep 500ms
