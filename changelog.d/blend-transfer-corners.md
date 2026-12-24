### Added

- `.blend` import evaluates the Data Transfer modifier's corner mapping by best matching face normal, and UV maps taken from a source with seams, each face keeping to one UV island as in Blender (#3277 by @houko)

### Fixed

- `.blend` import keeps each face's Data Transfer UV maps within one loose part of the source, as Blender does (#3277 by @houko)
- `.blend` import gives the corners whose Data Transfer projection ray misses the nearest face's data, and picks among alike corner normals by the nearest face, as Blender does (#3277 by @houko)
- `.blend` import stores the custom normals a Data Transfer modifier sets one per smooth fan, splitting fans whose corners take differing normals, as Blender does (#3277 by @houko)
