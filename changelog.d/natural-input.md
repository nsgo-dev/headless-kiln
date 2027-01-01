### Changed

- `kiln review -ground` stands a finished model on y = 0 too, rigged or not, and `-glb` writes it so (#3764 by @houko)
- `mirror: false` and the like switch an optional key of a CAD file off (#3764 by @houko)
- A hole of an `extrude2d` that reaches over the edge or into another hole is cut as the opening it draws instead of failing (#3764 by @houko)

### Fixed

- The errors for a hole beside its part, a sculpt's band beside its body and a fraction for a flag that counts give the value that works (#3764 by @houko)
