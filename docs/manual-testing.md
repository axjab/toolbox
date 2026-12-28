# Manual testing

Steps only a person can check. Automated checks live in `just check`.

## TUI

1. Run `just tui` in a terminal at 80×24.
   - Header shows `[tools] tui · <shown> of <total>`, a filter line, a pink table
     header and a purple selected row.
   - `↑`/`↓` and `j`/`k` move the selection; `g`/`G` jump to the top and bottom.
   - `/` starts filtering; type `remote` and rows narrow live; `esc` clears the
     filter; `enter` while filtering keeps it and returns to the table.
   - `s` cycles the status filter through all and each status; `esc` resets it.
   - `enter` on a row opens its detail pane full-width (below 100 columns) or
     beside the table at 2:3 width (100+ columns); `enter` or `esc` closes it.
     While the detail is open, `↑`/`↓` move to the next row and update the
     detail; `pgup`/`pgdn` scroll long details.
   - `e` edits the Note line inline in that pane; `enter` saves the note to
     the entry file and regenerates the README, `esc` cancels. `e` from the
     table opens the detail and starts editing directly.
   - `o` exits and prints the selected row's URL to stdout.
   - `q` quits without printing anything; `ctrl+c` always quits, even while
     editing a note.
2. Repeat at a wide terminal (≥ 100 columns): with no detail open, the table
   stops at 84 columns; with detail open, table and detail split the frame at
   2:3 proportions (bottom line help stays one line).
3. Shrink to 40 columns: the table drops to Name and Purpose (and Name, Status,
   Purpose at 48–71 columns) without wrapping or overlapping rows. With detail
   open, only the bordered detail pane is shown.
4. Run `just tui | head` and `just list`: without a terminal both print plain
   tab-separated rows (slug, status, category, stars, URL, purpose, decision,
   note). `just list remote` and `just tui --plain -s spotted` filter the same way.
   The TUI filter also matches note text.

## Owner-only actions

- `just add <link> <purpose words>` reads GitHub facts live and rewrites the
  README inventory; a link with no description needs a purpose.
- `just stars` imports starred repos not yet captured; give each a real purpose
  and decision with `just set` afterwards.
- `just refresh` re-reads every repo's facts; it must leave `just check` green.
- `just set <slug> note="…"` stores a one-line personal note; it appears in
  `just show`, `just find`, `just list` and the README Note column.
