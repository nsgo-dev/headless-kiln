### Added

- Add `kiln meshlets`, which splits every triangle primitive into mesh-shader meshlets with bounding spheres and backface cones and, with `-lod`, a Nanite-style cluster LOD DAG with watertight cuts, written to a `<model>.meshlets.json` sidecar (#2365 by @houko).
