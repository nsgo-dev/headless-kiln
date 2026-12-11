### Changed

- `kiln mesh -lods`, `kiln bakemaps -lods` and `kiln character` write coarser levels as `MSFT_lod` alternates outside the scene, so other importers no longer draw every level stacked, unless that would cost NSGo Game a node's levels; `-lod-layout` picks the layout (#232 by @houko).
- The parts of a `.glb` LOD level that UV seams hold more than 10% past their target are decimated across them by themselves; `-keep-seams` turns that off (#232 by @houko).

### Fixed

- LOD levels drop parts that draw nothing there, such as face decals whose expressions `-lod-shapes` removed, instead of keeping them at every level (#232 by @houko).
- Texture names no longer gain an `image <n> (...)` wrapper on every load and export (#232 by @houko).

### Removed

- The `lod-skinned-ignored` warning: NSGo Game now draws skinned LOD levels (#232 by @houko).
