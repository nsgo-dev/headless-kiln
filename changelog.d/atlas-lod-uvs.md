### Fixed

- Fix `kiln atlas` leaving coarser LOD levels on their old UVs: remap mode maps every level into its material's tile, and `-mode rebake` keeps coarser levels and carries the new UVs onto them instead of dropping them (#2294 by @houko).
