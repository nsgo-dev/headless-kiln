### Added

- Add `kiln inspect -contacts`, `-section axis=value` (with `-section-svg`) and `-thickness` for scenes, sculpts, CAD models and assemblies. (#N by @houko)
- Add `kiln check -min-clearance` and `-min-wall`, failing with `parts-intersect`, `clearance-too-small` and `wall-too-thin` on the line to change. (#N by @houko)

### Changed

- Make `kiln inspect -measure` exact between concave meshes and report `intersecting` and `penetration`. (#N by @houko)
