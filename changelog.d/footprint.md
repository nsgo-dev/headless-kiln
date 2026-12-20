### Added

- Add `kiln footprint`, which computes NSGo Game `pkg/placement` footprints of models, scenes and PNG sprites on square or hex lattices from their top-down ground silhouette (`-coverage`, `-height-min` for overhangs, `-fill-holes`), with an `origin`, `center` or `bottom-center` pivot, rotations derived from the shape's symmetry, `-requires`, `-forbids`, `-adjacent` and `-tags` lists, door and entrance nodes adding a `road` adjacency, merging into an existing footprint document, a `-preview` image and `-json`. (#2580 by @houko)
