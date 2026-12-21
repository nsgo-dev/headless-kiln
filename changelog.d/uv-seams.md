### Added

- Add seam sources to `kiln uv -seams` for `-project smart`, `lscm`, `abf` and `follow-quads`: `material` cuts where an object's materials meet while unwrapping its parts as one surface, `vgroup:<name>` cuts round a joint, colour-channel or custom-attribute vertex group, `edges:<file>` cuts listed edges given as vertex indices or positions, and `keep` keeps the seams the input UVs already have, each combinable with `auto`, `sharp` or `symmetry` (#2711 by @houko)
