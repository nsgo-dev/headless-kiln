### Changed

- `kiln lodpack -repair` no longer fills holes, which made LOD0 heavier than the model, unless the new `-fill-holes` is given (#NUM by @houko)
- `kiln lodpack` warns when a level misses its triangle target, loses a part's thickness or switches in right after the one before it, and writes `targetTriangles` and `ratioReached` for each level (#NUM by @houko)
- `kiln meshdecimate`, `kiln lowpoly` and `kiln meshshadow` warn when they stop more than 10% above the triangles asked, and name what holds them there (#NUM by @houko)
- `kiln meshclean -all` keeps UV seams, whose welding left textured faces without UV area, unless `-ignore-seams` is given, and `-fill-holes` works without either (#NUM by @houko)
- The help of `kiln lodgen`, `kiln lodpack` and `kiln mesh -lods` says when to use which of them (#NUM by @houko)

### Fixed

- `kiln cap`, `kiln meshclean -fill-holes` and `kiln lodpack` take the border between two materials and the seams of UVs and hard edges for closed, and cap a hole that runs along several materials once (#NUM by @houko)
- `kiln cap` leaves no triangles without area where a hole's rim has vertices along a straight side (#NUM by @houko)
- `kiln destruct` and `kiln damage` fracture props whose parts touch or overlap, such as the crates, barrels and chests of `kiln gen mesh` (#NUM by @houko)
- `kiln check -budget` no longer counts edges where closed shells or parts only touch as non-manifold, and its fix for an unhealthy topology names a command that removes what it found (#NUM by @houko)
