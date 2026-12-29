### Changed

- `kiln destruct` gives the outer faces of a prop of several materials the prop's own material names instead of `destruct_outer`, which a prop of one material keeps (#3535 by @houko)

### Fixed

- Fix `kiln destruct` drawing every outer face of a kit with one material: chunks and the intact mesh keep the materials, UVs, textures and vertex colours of the prop's own faces, and only cut faces have the inner material (#3535 by @houko)
- Fix `kiln destruct` drawing an `.obj` or `.gltf` prop with the `-material` preset's colours instead of its own (#3535 by @houko)
