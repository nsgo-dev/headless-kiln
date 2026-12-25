### Changed

- The border tiles of staggered `kiln tilemap` maps now continue the terrain past the map's edge, instead of sometimes ending it there (#3309 by @houko)
- `kiln tilemap -o` writes the NSGo Game terrain of blob and Wang edge tilesets for staggered maps too, and `ApplyAutotile` repaints them as Kiln does (#3309 by @houko)
