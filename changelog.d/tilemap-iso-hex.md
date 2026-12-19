### Added

- Lay `kiln tilemap` maps out on isometric, staggered and hexagonal grids (`-orientation`, `-stagger-axis`, `-stagger-index`) for Tiled and Godot 4, autotiling each cell from the neighbours that grid gives it (#2448 by @houko).
- Trace a light occluder for every walls tile with `kiln tilemap -occluders`, written as Godot `OccluderPolygon2D`s on the map's TileSet and as an `occluders` object group in the Tiled map (#2448 by @houko).
- Collapse `kiln tilemap` plans by wave function collapse over the neighbourhoods the tileset draws with `-gen wfc` (#2448 by @houko).
