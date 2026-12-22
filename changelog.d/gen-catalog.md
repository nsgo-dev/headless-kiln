### Changed

- Run kiln's 1,193 procedural generators as `kiln gen mesh <kind>` and `kiln gen tex <kind>`, such as `kiln gen mesh backhoe` for `kiln meshbackhoe` (#2791 by @houko)
- Find a generator with `kiln gen -list` or `kiln gen -search "<words>"` (#2791 by @houko)
- Write `"command": "gen"` and a new `"generator"` field, such as `"mesh/backhoe"`, in a generator's `-json` document (#2791 by @houko)
- Show the generator families with exit 0 for a bare `kiln gen` instead of a usage error (#2791 by @houko)

### Removed

- Remove the top-level `mesh…` and `tex…` generator commands, whose old names now exit 2 with the `kiln gen` command to run instead (#2791 by @houko)
