### Added

- Add `kiln hlod`, clustering a level's static props per grid cell into one proxy mesh with one atlas material (merge-and-decimate or voxel remesh, optionally a second level over 2x2 cells) and, with `-write-scene`, handing each cell over to its proxy at a distance through `visibilityRange` with `fade: dependencies` (#2310 by @houko).
