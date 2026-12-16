### Added

- Add `kiln shape join`, `transfer` and `from-pose`, Blender's Join as Shapes (by vertex order or nearest position within a tolerance), Transfer Shape Key across topologies through a Surface Deform binding, and Apply as Shape Key of a skinned pose (optionally relative to another pose) (#2186 by @houko).

### Fixed

- Keep the clips a model already has in the output of `kiln shape` and `kiln surfacedeform -morphs` that add morph targets to a mesh they animate, instead of failing the export with a weights count mismatch (#2186 by @houko).
