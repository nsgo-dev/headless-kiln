### Changed

- `mesh` and the mesh tools that write back their input keep a model's animation clips in .fbx and .dae, and the first clip in .usda and .usdz (#3452 by @houko)
- `pivot` keeps skins and clips in .fbx, .dae, .usda and .usdz, and from inputs other than .glb (#3452 by @houko)

### Fixed

- `merge`, `parts merge`, `parts filter`, `mesh`, `pivot` and the mesh tools report the skins and clips their output leaves out as `model-dropped-content`, by count and name (#3452 by @houko)
- `mesh` reports the channels of a clip that an .fbx, .dae, .usda or .usdz output cannot carry, as it did for a .glb (#3452 by @houko)
- `pivot` no longer says a skin is missing from an .fbx that has it (#3452 by @houko)
