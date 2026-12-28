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
   - `enter` on a row exits and prints that row's URL to stdout.
   - `q` quits without printing anything; `ctrl+c` always quits.
2. Repeat at a wide terminal (≥ 100 columns): the table stops at 84 columns and
   keeps the Purpose column readable.
3. Shrink to 40 columns: the table drops to Name, Status and Purpose without
   wrapping or overlapping rows.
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
