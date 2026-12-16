### Added

- Add `kiln rig -mirror-tolerance` and report the exact, nearest-surface and missing mirror matches of `-mirror-weights`, listing the vertices without an exact mirror with their distance to the source surface (#2203 by @houko).

### Changed

- Make `kiln rig -mirror-weights` copy the source vertex at a mirrored position exactly, sample only the source side's surface, keep already symmetric centre-line vertices and vertices with no source, and pair bones by humanoid role as `kiln clip mirror` does (#2203 by @houko).
