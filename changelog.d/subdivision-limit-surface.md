### Added

- `kiln subdiv -scheme catmull` puts vertices on the limit surface as Blender does and reads the polygons of `.obj` and `.ply` cages; `kiln subdiv` and `subsurf` in `kiln cad` files take up to 6 levels (#3587 by @houko)

### Changed

- `kiln subdiv -scheme catmull` and the `catmull_clark` stack step write the limit surface unless `-limit=false`, and read partial creases as Blender's sharpness (#3587 by @houko)
- `kiln subdiv -scheme catmull` takes a tenth of the processor time and a fifth of the memory, and large binary `.ply` files are written on every core (#3587 by @houko)
