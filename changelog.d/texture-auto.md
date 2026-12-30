### Added

- `kiln texture -auto` gives every flat-coloured material of a model the wood grain, metal, stone, cloth, leather, rope, foliage or paint detail its name and look call for, and `kiln gen mesh` points to it (#3567 by @houko)

### Changed

- A sculpt's paint primitive may name a `group`, which gives it the group's frame (#3567 by @houko)

### Fixed

- `kiln cad -bake-ao` sizes each part's occlusion map by its surface, so a model of a hundred parts bakes in seconds rather than minutes (#3567 by @houko)
- A command or flags handed over as one word, as zsh does with a variable such as `"clip quadruped"` or `"-size 640x480 -msaa 4"`, run (#3567 by @houko)
- `kiln check` no longer warns about UVs outside 0..1 under a texture that repeats, which is how tiled maps are laid out (#3567 by @houko)
