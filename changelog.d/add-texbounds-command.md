### Added

- Add `kiln texbounds`, auditing a texture's alpha channel to compute its exact tight non-transparent bounding box, wasted border percentage, opaque/semi-transparent/transparent pixel counts, and recommended glTF alpha mode (`OPAQUE`, `MASK`, or `BLEND`), with optional tightly trimmed PNG output (`-o`) supporting `-alpha-threshold`, `-margin`, `-pow2`, and `-square`.
