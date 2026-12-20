### Added

- Add `kiln spawns -engine nsgo` and `-write-scene`, which write the team spawns, respawns, pickups and objectives into an NSGo Game scene as objects grouped by kind, team and pickup kind with `trigger3d` cylinders on pickups and objectives, and `-preview` for a top-down PNG of them. (#2635 by @houko)

### Fixed

- Fix `kiln spawns` failing when the folder of its `-o` file, by default `out/`, does not exist yet. (#2635 by @houko)
