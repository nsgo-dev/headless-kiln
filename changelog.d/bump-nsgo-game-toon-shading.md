### Added

- Material files' `toon` block takes `smoothness` for soft band edges, `threshold` for the N·L of the first band edge and `shadowColor` for the hue of the darkest band and cast shadows (#183 by @houko).
- `materialOverlay: true` on a scene object keeps its model's own materials and textures under a material file's toon shading, outline and rim (#183 by @houko).

### Fixed

- Cast shadows on toon materials no longer draw a ring of the middle band around their edge or stripe lit surfaces (#183 by @houko).
- Material outlines no longer draw rows of dashes across smooth surfaces of sculpted meshes (#183 by @houko).
