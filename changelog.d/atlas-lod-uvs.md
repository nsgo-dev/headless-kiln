### Fixed

- Fix `kiln atlas` leaving coarser LOD levels on their old UVs and out of its output: remap mode maps every level into its material's tile, `-mode rebake` carries the new UVs onto the levels instead of dropping them, and the written GLB keeps the chain as `<node>_LOD<n>` nodes with an import sidecar, as `kiln glbopt` writes it (#2294 by @houko).
