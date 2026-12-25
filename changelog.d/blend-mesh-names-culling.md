### Changed

- `.blend` conversion names each glTF mesh after its mesh data, as Blender's glTF exporter does, while the node keeps the object's name (#3312 by @houko)

### Fixed

- `-renderer pathtrace` shades the back faces of `.blend` materials with Backface Culling, as Cycles does, while raster renders still cull them (#3312 by @houko)
