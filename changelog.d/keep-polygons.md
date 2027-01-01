### Added

- Keep quads and n-gons through mesh edits, from .obj, .ply, .fbx, .blend, .dae and USD back to them. (#3594 by @houko)
- Note a model's quads and n-gons in .glb files, where other programs see the same triangles as before. (#3594 by @houko)
- Name the quads and n-gons that `kiln gen` and `kiln cad` build in the models they write. (#3594 by @houko)
- Write `kiln inset` results to every mesh format, and read every model format in it and `kiln meshextrude`. (#3594 by @houko)
- Carry vertex colours through `kiln boolean`. (#3594 by @houko)

### Changed

- Inset, extrude, bevel and cut whole quads and n-gons of a model that has them, not their triangles. (#3594 by @houko)
- Write the quads of `kiln remesh` as quads unless `-quads=false`. (#3594 by @houko)
- Split the quads of .dae, .abc and USD files from their first corner, as those of .obj and .fbx files are, so a bent quad keeps its shape from format to format. (#3594 by @houko)

### Fixed

- Keep a box a box in the levels of `kiln lodgen` and `kiln mesh -decimate` that cannot come down to their triangles anyway (#3678 by @houko)
