### Added

- Add `source` to `*.character.yaml`, so `kiln character` builds from a model and concept art already generated, without a request or a key (#211 by @houko).
- Add the `game` settings and the mesh, texture, toon, rig, expressions, clips, export and review steps to `kiln character`, writing a toon glb with LODs and springs, a `.vrm` from `game.authors`, a USD-ready glb and review sheets, with the hair and skirt springs' swing keyed in every clip (#211 by @houko).
- Add `kiln mesh -lod-shapes`, which keeps morph targets on the finest LOD levels only (#211 by @houko).
- Add `kiln mesh -normalize-height`, which scales a model to a height however wide its arms or props reach (#211 by @houko).

### Changed

- `kiln character` scales the model to the character's height before rigging, and always rigs unless `game.rig` is false; `-rig` is gone and `-until` stops after a step (#211 by @houko).

### Fixed

- `kiln mesh -lods` keeps a rigged model's `VRMC_springBone` springs in its LOD chain (#211 by @houko).
