### Added

- `kiln assets get` writes the credit (author, SPDX licence, page and attribution line) into an NSGo Game import sidecar beside every downloaded file, so `go tool game release` and `go tool game credits` list the asset (#157 by @houko).
- `kiln sprite -pixel-art` writes `image.filter: nearest` into the sheet's import sidecar, with the slice and each frame's pivot for an untrimmed sheet (#157 by @houko).
- `lod-skinned-ignored` warns when `-lods` gives a skinned object levels NSGo Game does not draw, and `lod-skipped` when a node keeps one level (#157 by @houko).

### Changed

- `kiln mesh -lods` and `kiln bakemaps -lods` write one `.glb` whose `<node>_LOD<n>` nodes share its textures, with an import sidecar holding each level's `minScreenRatio`, instead of a file per level and `lods.json`, so NSGo Game loads the chain (#157 by @houko).
- `-lods` ratios must decrease, and the `lods.json` of `.obj`, `.stl`, `.3mf` and `.step` chains names each file relative to itself (#157 by @houko).
