### Changed

- `glbopt` writes `out/<name>-glbopt.glb` by default, so it no longer overwrites the `out/<name>-optimized.glb` of `optimize` (#3458 by @houko)
- A file or folder named by a flag or argument that cannot be read, such as a missing `-edge-marks`, `-font` or `-tileset`, fails with exit 1 instead of 2, and an output extension a texture command cannot write is a wrong call, exit 2 (#3458 by @houko)

### Fixed

- `bisect` cuts a model at its middle by default, and explains a cut that leaves nothing (#3458 by @houko)
- `meshquantize -grid` snaps vertices in world space, also under a scaled or shared node (#3458 by @houko)
- `glbtex` rejects `-o` without `-mode pack` instead of ignoring it (#3458 by @houko)
- `texpack`, `texblend`, `dilate` and `scopes` reject an `-o` that does not end in .png instead of writing a PNG under that name (#3458 by @houko)
- `roadnet` without an input says what it needs, and `convert` names a missing `.obj`, `.stl` or `.gltf` input (#3458 by @houko)
