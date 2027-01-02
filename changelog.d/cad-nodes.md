### Added

- Add `motion` to CAD files and assemblies, a clip that spins, swings, bobs, turns or slides parts, and `pivot` for where a part turns (#3794 by @houko)

### Changed

- Write one named node for each entry of a CAD file's `parts`, with its origin and one draw call a material, in `kiln cad` and `kiln review -glb`: node names of files with groups or patterns change, and `kiln cad -parts` keeps the old ones (#3794 by @houko)
- Find the parts inside such a node by name in `kiln review -at`, `kiln parts list` and the z-fighting finding of `kiln check` (#3794 by @houko)
