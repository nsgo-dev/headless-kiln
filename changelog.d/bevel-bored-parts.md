### Fixed

- Round every sharp edge of a part with bores and pockets with cad `bevel`, which failed with `cad-non-manifold` (#3573 by @houko)
- Keep `kiln bevel` closed and free of zero-area triangles on models with holes or needle triangles (#3573 by @houko)

### Changed

- Narrow only the edges with no room when cad `bevel` or `kiln bevel` clamps a width, not the whole part's (#3573 by @houko)
