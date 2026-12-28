### Changed

- `kiln glbopt` and `kiln atlas` warn (`lod-skipped`) naming each coarser LOD level NSGo Game cannot load, such as one skinned to a joint the finest level lacks, and leave it out (#NUM by @houko)

### Fixed

- `kiln atlas` keeps a coarser LOD level's own transform, extras, mesh name, child meshes and weights animation, and the unskinned levels of a skinned model (#NUM by @houko)
- `kiln glbopt` keeps the face decals of an `MSFT_lod` body under the level they came with, and the file's own thresholds for a last level that draws nothing (#NUM by @houko)
- `kiln render` and the other views draw a mesh below a coarser LOD level, such as its face decals, at that level alone, and `inspect`, `check`, `perf`, bakes and exports leave it out (#NUM by @houko)
