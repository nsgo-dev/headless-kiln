### Added

- Add `kiln mesh -add-shape name=file`, which turns a deformed copy of a model (a `-bend` or `-twist` output, an assembly or CAD part posed elsewhere) into a morph target that decimation and `-lods` carry (#190 by @houko).
- Add `-collision bones[:capsule|box]`, which fits a hitbox per bone of a skinned model to the vertices it dominates and writes it under its joint as `<bone>-capsulecolonly` or `<bone>-boxcolonly` (#190 by @houko).

### Fixed

- Keep morph targets through `kiln mesh -decimate`, `-target-tris`, `-subdivide`, `-unwrap-uv` and every `-lods` level instead of dropping them (#190 by @houko).
- Apply `kiln mesh -normalize-size`, `-center` and `-ground` to models with morph targets, whose output used to keep the original placement, and refuse `-repair` and the deformers on them instead of writing the mesh unchanged (#190 by @houko).
