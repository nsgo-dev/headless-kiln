### Changed

- `lodgen`, `mesh -decimate`, `-target-tris` and `-lods` reach far lower triangle counts on models with hard edges, bands and many UV charts, and keep thin bands such as a barrel's hoops visible (#3466 by @houko)

### Fixed

- `lodgen` and `mesh` no longer cut corners off a box, or open a cylinder along its seam, when its faces' shared vertices differ by float rounding (#3466 by @houko)
- `lodgen -far-lod` without `-far-screen` switches to the card at half the coarsest level's `screenSize` instead of failing when that level switches in at 0.02 or less (#3466 by @houko)
