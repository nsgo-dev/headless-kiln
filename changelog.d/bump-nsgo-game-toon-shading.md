### Added

- Material files' `toon` block takes `smoothness`, `threshold` and `shadowColor` for soft band edges, the first edge's N·L and the shadow hue (#183 by @houko).
- `materialOverlay: true` on a scene object keeps its model's own materials and textures under a material file's toon shading, outline and rim (#183 by @houko).

### Fixed

- Cast shadows on toon materials no longer draw a ring of the middle band around their edge or stripe lit surfaces (#183 by @houko).
- Material outlines no longer draw rows of dashes across smooth surfaces of sculpted meshes (#183 by @houko).
