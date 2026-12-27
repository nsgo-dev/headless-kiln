### Fixed

- `kiln glbopt` no longer draws every level of an `MSFT_lod` chain at once when its alternates have names of their own, which become `<node>_LOD<n>` (#3516 by @houko)
- `kiln glbopt` keeps the names of materials that only the coarser levels of a `.gltf` use (#3516 by @houko)
