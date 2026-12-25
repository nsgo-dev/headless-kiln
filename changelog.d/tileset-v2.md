### Changed

- `kiln tileset -nsgo` and `kiln tilemap -o` write terrains in edge mode `extend`, so NSGo Game's `ApplyAutotile` repaints a Kiln map's edge cells as Kiln painted them (#3249 by @houko)
- `kiln tileset -nsgo` writes a Wang corner sheet as an NSGo Game `corner` terrain; `kiln tilemap -o` still leaves the terrain out for a Wang corner map, whose corners NSGo Game reads from the cells around them (#3249 by @houko)
- The NSGo Game tilesets hold each collision polygon once, on physics layer `collision`, and `kiln tilemap -o`'s walls `occluder2d` casts from that layer instead of the tiles' default shapes (#3249 by @houko)
- Top-down NSGo Game tilesets give every island of a tile as a navigation polygon instead of its largest, and `kiln tilemap -o` writes them on maps with a walls layer too, for a game to bake from the ground layer with `navbake.TilemapLayersOptions.MapLayers` (#3249 by @houko)
