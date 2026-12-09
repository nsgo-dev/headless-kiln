### Added

- A CAD `text` primitive extrudes one line of the embedded Go fonts into a watertight solid, ready to emboss or engrave (#118 by @houko).
- A CAD `thread` with `size` is an ISO metric thread with the coarse pitch by default, external or internal, right- or left-handed, with chamfered ends, so `size: 8` cuts an M8 nut (#118 by @houko).
- The CAD `remesh` op rebuilds a part as an even smooth surface with the sculpt mesher (#118 by @houko).

### Fixed

- `kiln cad -preview`, UV checker, overlay and denoise renders no longer drop the triangles of millimetre-scale parts, such as thread flanks, as degenerate (#118 by @houko).
