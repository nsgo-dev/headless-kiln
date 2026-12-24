### Changed

- `kiln rtsmap` writes the grid as NSGo Game's `rts.Map` in `<name>.rts.yaml`, with ramps where walkable ground crosses one cliff level, start locations and resource sites, and its fog from `Map.Fog`; the Tiled map moves behind `-tiled`, a level may rise at most 127 cliff levels, and walkable steps of more than one level warn `rtsmap-steep-step` (#3246 by @houko)
