### Fixed

- Round every sharp edge of a part with bores and pockets with cad `bevel`, which failed with `cad-non-manifold` (#3573 by @houko)
- Bevel two holes, or a hole and an edge, closer than two widths with cad `bevel` by narrowing them, which failed as a part passing through itself (#3573 by @houko)
- Keep `kiln bevel` closed and free of zero-area triangles on models with holes or needle triangles (#3573 by @houko)
- Close `kiln bevel` where bevels end an unbeveled edge at different points, such as around a cylinder cut off at a slant (#3573 by @houko)

### Changed

- Narrow only the edges with no room when cad `bevel` or `kiln bevel` clamps a width, not the whole part's (#3573 by @houko)
