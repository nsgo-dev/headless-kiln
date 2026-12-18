### Added

- Add `kiln trim hotspot`, which assigns each planar or existing UV island to the trim-sheet rect that best fits its aspect ratio and texel density, turns it to the rect's long axis, fits it inside a margin (tiling past the rect only along a `tileU`/`tileV` axis) and reports each island's rect, scale error and density; trim-sheet strips gain `tags` (selected with `-tags`) and `tileV` (#2355 by @houko).
