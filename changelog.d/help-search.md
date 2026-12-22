### Added

- Add `kiln help -search "<task>"` (also `-s`): rank the commands that fit a task described in your own words and list the best 20, offline and the same on every run (#2790 by @houko)
- Add `kiln help -all` for the full command list grouped by purpose, and `-json` for every form of `kiln help`, including one command's flags (#2790 by @houko)

### Changed

- `kiln help` prints a short overview of the core commands of each purpose instead of all of them, so it fits in an agent's tool output, and the agent skill now starts from it and `kiln help -search` (#2790 by @houko)
