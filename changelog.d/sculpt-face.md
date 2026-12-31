### Changed

- `kiln sculpt`, `views` and `render` bake a sculpt's colours into a texture by default when an `op: paint` is finer than the mesh's triangles, so painted faces are sharp without a flag; `-color-texture off` keeps vertex colours (#3603 by @houko)
- Painted lines and dots written a little in front of a sculpt's surface or behind it are laid on it, and `snap: false` keeps one where it is written (#3603 by @houko)

### Added

- `sculpt-paint-gap` warns about a painted line that is partly too far from the surface to show (#3603 by @houko)

### Fixed

- `sculpt-paint-unused` no longer warns about paint that shows between the mesh's vertices, and says how far a paint lies from the surface (#3603 by @houko)
- Sculpt normal maps show no ribs along hair and other tubes, and `section: crescent` has no crease along its rims (#3603 by @houko)
- Mirrored separate shells close to the mirror plane are sampled as finely as those farther out (#3603 by @houko)
- An unknown sculpt `shape` gives one error that names the shapes and how to write a cylinder or cone (#3603 by @houko)
- `kiln gen mesh` no longer says that a tree or prop with images of its own has flat colours (#3603 by @houko)
