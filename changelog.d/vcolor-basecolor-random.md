### Added

- Add `basecolor` (material base colour times its texture at each vertex's UV; `-bake basecolor` then clears the factor and texture) and `random` (one seeded value per loose part, `-seed`) fields to `kiln vcolor` for texture-free assets and per-island shader variation (#2241 by @houko).
