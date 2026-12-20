### Added

- Add `kiln jumpcheck`: prove which exits and pickups of a 2D platformer level from a Tiled map or an LDtk project the player reaches, with a search that steps NSGo Game's platformer controller with the game's config through runs, jumps of every height, coyote time, air jumps, dashes, wall jumps and one-way drops, reporting unreachable targets, one-way traps and softlocks by tile, with an overlay of reachable tiles and jump arcs and JUnit or SARIF reports. (#2558 by @houko)
