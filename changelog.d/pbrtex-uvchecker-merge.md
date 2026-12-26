### Added

- Make concrete, bark, rippled sand and sci-fi hexagon panels with `kiln texture -preset concrete`, `bark`, `sand-ripples` and `hex-scifi`, and honeycombs in texture stacks with the pattern `hexes` (#3454 by @houko)
- Draw Blender's color and UV test grids, a radial grid and a UV gradient with `kiln gen tex uvgrid -style color-grid`, `uv-grid`, `radial` and `gradient` (#3454 by @houko)

### Changed

- Wear the ridges and soil the hollows of the texture's own height with `-edge-wear` and `-crevice-grime` of `kiln texture` and `kiln material` when no `-ao` or `-curvature` map is given, where they had no effect (#3454 by @houko)

### Removed

- Remove `kiln pbrtex`, merged into `kiln texture -preset`, and `kiln uvchecker`, merged into `kiln gen tex uvgrid` (#3454 by @houko)
