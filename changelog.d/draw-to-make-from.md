### Added

- `kiln draw -o part.png` writes the drawing as a picture (#3635 by @houko)
- `kiln draw` calls out counterbores, countersinks, bolt circles and the radii of corners and fillets, and dimensions hole pitches and the heights of steps and walls (#3635 by @houko)

### Changed

- `kiln compare` and `kiln fit` take a CAD part drawn round the origin as standing on the ground when that fits the reference better (#3635 by @houko)

### Fixed

- A `revolve` whose open profile starts and ends off the axis makes a ring instead of a solid, with a warning that says how to get the solid (#3635 by @houko)
- Drawings have no stray lines across flat faces that a boolean has cut (#3635 by @houko)
