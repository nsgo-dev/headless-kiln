### Added

- `path: {smooth: [[x, y, z], ...]}` bends a CAD sweep through its points without corners, and `path: {helix: r, turns: n, height: h}` makes springs and coils (#3641 by @houko)

### Changed

- The skill's example weapon has a glass cell with a coil, louvres, cooling fins, a gauge and a hose, and the recipe says what makes a gadget look designed (#3641 by @houko)
- CAD patterns accept `circular` and `polar` for `radial` (#3641 by @houko)

### Fixed

- `kiln spec cad path` and other keys that only one shape takes print that shape instead of an error that suggests the same key (#3641 by @houko)
