# tools: the inventory of every tool I use or may use.
#
#   help      show this list
#   add       capture one or more links or repos
#   find      find saved entries by words, status or category
#   list      print saved entries as plain rows
#   show      show one entry and its GitHub facts
#   set       change one entry's fields
#   tui       browse saved entries in a searchable table
#   scan      show repos new on trendshift.io
#   stars     import GitHub stars not captured yet
#   refresh   re-read GitHub facts for every repo
#   render    regenerate the README inventory
#   check     validate entries, the README, the justfile and the Go code
#   update    fast-forward this repo
#
# Settings: add, scan, stars, refresh and show read GitHub (gh auth login).
# help, find, list, tui, render and check are offline.

set shell := ["bash", "-euo", "pipefail", "-c"]
set positional-arguments

# Show this list
help:
    @just --justfile {{ quote(justfile()) }} --list --unsorted --no-aliases

# Capture one or more links or repos; purpose words go after a single link
[no-exit-message]
add *args:
    @bin/tool add "$@"

# Find saved entries by words, status or category
[no-exit-message]
find *args:
    @bin/tool find "$@"

# Print saved entries as plain tab-separated rows
[no-exit-message]
list *args:
    @bin/tool tui --plain "$@"

# Show one entry and its GitHub facts
[no-exit-message]
show slug:
    @bin/tool show "$@"

# Change one entry's fields
[no-exit-message]
set slug *fields:
    @bin/tool set "$@"

# Browse saved entries in a searchable table
[no-exit-message]
tui *args:
    @bin/tool tui "$@"

# Show repos new on trendshift.io
[no-exit-message]
scan *args:
    @bin/tool scan "$@"

# Import GitHub stars not captured yet
[no-exit-message]
stars *args:
    @bin/tool stars "$@"

# Re-read GitHub facts for every repo
[no-exit-message]
refresh:
    @bin/tool refresh

# Regenerate the README inventory
[no-exit-message]
render:
    @bin/tool render

# Validate entries, the README, the justfile and the Go code
[no-exit-message]
check:
    @scripts/check.sh

# Fast-forward this repo
[no-exit-message]
update:
    @git pull --ff-only
