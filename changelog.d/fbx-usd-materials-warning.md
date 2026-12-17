### Fixed

- `kiln cad` and `kiln sculpt` no longer warn that `.fbx`, `.usda` and `.usdz` outputs drop materials: a sculpt keeps one part per material in them, as in `.glb`, and a CAD `.fbx` gets UVs like the other formats that carry them (#2208 by @houko).
