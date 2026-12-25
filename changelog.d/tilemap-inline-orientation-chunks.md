### Changed

- `kiln tilemap -o` writes isometric, staggered and hexagonal maps as inline NSGo Game scene grids in their own orientation, with collision polygons, occluders and markers placed where NSGo Game puts the cells, so they no longer need `-tmx`, which is also no longer the default output for them (#3247 by @houko)
- `kiln tilemap -chunks N -o` keeps the scene's `map` layer and names the chunk files in its grid, so NSGo Game streams them as the view moves with no game code, now on every grid; a chunked Tiled world (`-tmx`) stays orthogonal only (#3247 by @houko)
- `kiln tilemap -o` leaves the terrain out of a staggered map's tileset, since NSGo Game's autotiler does not match a staggered map's neighbours (#3247 by @houko)
