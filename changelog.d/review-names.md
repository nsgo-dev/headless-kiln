### Added

- `kiln review -at` takes the names a sculpt file gives its groups and primitives, for the file and for the `.glb` built of it (#3784 by @houko)

### Changed

- Every `-fps` takes a fraction, the nearest whole rate where a command counts frames, as `-fps 7.5` (#3784 by @houko)
- A CAD file may name a value once with `&name` and take it again with `*name` and `<<: *name` (#3784 by @houko)
- `kiln parts model.glb` lists the model's parts, and filters them with `-keep` or `-drop`, without `list` or `filter` before the model (#3784 by @houko)
- A bare `edges: 0.4` in a CAD file in `mm`, `cm` or `in` is a bevel 0.4 units wide, as no share is above 0.25 (#3784 by @houko)

### Fixed

- A CAD `revolve` part of the way round whose outline goes up one side of a wall and down the other makes a slice of the wall, and not one down to the axis that passes through itself (#3784 by @houko)
