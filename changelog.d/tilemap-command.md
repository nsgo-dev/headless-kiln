### Added

- Add `kiln tilemap`, which lays out a BSP dungeon, ASCII map or cave with a `kiln tileset` sheet by its blob or Wang rules, with seeded variants, optional flips and merged collision rectangles, and writes it as a Tiled map, a Godot 4.3+ TileMapLayer scene with optional navigation, and an NSGo Game scene (#2427 by @houko).

### Fixed

- `kiln render` draws the tiles of 2D scenes whose tilemaps use a YAML tileset or a Tiled or LDtk map, which came out empty (#2427 by @houko).
