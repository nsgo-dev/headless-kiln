### Fixed

- A `.blend` import now computes corner normals in single precision as Blender does, so it welds the same vertices as Blender's glTF exporter, which merges corners whose normals agree to four decimals (#3305 by @houko).
