### Fixed

- Keep the LOD chains of a `.glb` through `kiln glbopt`, in their MSFT_lod or `_LOD<n>` sibling layout with their screen coverage, optimizing every level on its own and writing the thresholds to the output's import sidecar (#2257 by @houko).
