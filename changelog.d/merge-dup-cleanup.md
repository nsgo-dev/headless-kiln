### Added

- `kiln mirror -axis` takes several axes such as `xz`, and `mirror` gains `-flip-v`, `-recompute-normals`, `-recalc-tangents` and `-world` to mirror in world space (#2777 by @houko)
- `kiln bisect -recompute-normals` recomputes smooth normals after the cut (#2777 by @houko)
- `kiln merge` accepts a single input and gains `-dedup-verts` and `-recompute-normals` (#2777 by @houko)
- `kiln weld -keep-degenerates` keeps the triangles a weld collapses (#2777 by @houko)
- `kiln meshclean` gains `-remove-duplicates` and `-fix-normals` (#2777 by @houko)
- `kiln meshexplode -weld-tol` sets the distance that joins loose parts (#2777 by @houko)

### Changed

- `kiln meshexplode -proportional` now also scales `-mode axis` offsets by each part's distance from the assembly centre (#2777 by @houko)

### Removed

- Remove `kiln meshmirror`, `meshsymmetry` and `symmetrize` (merged into `mirror`), `meshslice` and `meshcut` (into `bisect`), `meshsplit` (into `split`), `meshmerge` (into `merge`), `meshweld` (into `weld`), `meshrepair` (into `meshclean`) and `explode` (into `meshexplode`); running one fails with the command and flags to use instead (#2777 by @houko)
