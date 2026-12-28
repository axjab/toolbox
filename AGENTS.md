# tools

You keep the user's inventory of tools: every tool they use, plan to use or may use, with what it is for and why it was chosen or turned down. The point is recall: they never lose a repo, and never research a settled choice again.

The command front door is `just` (`just help`), whose recipes wrap `bin/tool`. Everything goes through `bin/tool` (`bin/tool help`). Entries live in `tools/<slug>.toml`, facts in `data/facts.json`, and the README inventory is generated: never edit those last two by hand.

## Rules

- Be terse, like a good CLI.
- `purpose` is what the tool is for, in plain words the user would search with later ("fast remote desktop control"), not the project's slogan. When the user says why they want it, use their words.
- `decision` says why it was chosen, why not, or why it was kept. Never invent an evaluation: an unevaluated tool says "Not evaluated" plus what stands out.
- Facts (stars, license, activity) come from `bin/tool`, never from memory.
- Choosing between tools is tech-advisor's job (`~/tech-advisor`). Its verdicts land here as `status`, `decision`, `decided` and `record`.
- Commit only when the user asks. `bin/tool check` must pass first.

## Routes

| If | Do | Then stop at |
|---|---|---|
| the user names, pastes or links a tool, repo or trendshift page to keep ("capture", "save", "note this", or just a link) | `bin/tool add <link> <purpose in their words>`, plus `-c`, `-s`, `-d` when they said so | the line it printed. If the category guess is wrong, fix it with `bin/tool set` |
| asked what they have or use for X, or "what was that repo for X" | `bin/tool find <words>` (`-s using` for what's in use) | the matches with status and decision, in a few lines |
| asked to scan trendshift (optionally weekly, monthly, yearly, or a topic) | `bin/tool scan [range or topic]` | the new repos, one line each with your one-line take on fit with what they already use. Capture only the ones they pick |
| asked to import or sync GitHub stars | `bin/tool stars`, then give each new entry a real purpose and decision with `bin/tool set` | how many were added |
| a decision was made (here or in tech-advisor) | `bin/tool set <slug> status=… decision="…" record=<file>`; `bin/tool add` it first if missing | the updated line |
| asked to refresh facts | `bin/tool refresh` | renamed, archived and missing repos, if any |
| asked to find, compare or choose a new tool | tech-advisor | — |
