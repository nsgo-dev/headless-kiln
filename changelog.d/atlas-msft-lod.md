### Fixed

- Fix `kiln atlas` dropping the coarser levels of a `.glb` whose LOD chains are `MSFT_lod` alternates: each level now maps onto the atlas with its part in both modes, and the written GLB keeps the chains as `MSFT_lod` alternates with their screen coverage, as `kiln glbopt` writes them (#2296 by @houko).
