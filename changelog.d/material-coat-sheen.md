### Added

- CAD and sculpt materials take `clearcoat`, `clearcoatRoughness`, `sheen` (`color`, `strength`, `roughness`) and `subsurface` (`amount`, `color`, `radius`), as material files do, and `.glb` output keeps clearcoat, sheen and thin subsurface as `KHR_materials_clearcoat`, `KHR_materials_sheen` and `KHR_materials_diffuse_transmission` (#245 by @houko).
- Warn with `export-attribute-dropped` when a material's subsurface has a `radius` above 0, which a `.glb` cannot keep, and with `-renderer pathtrace` about the sheen and subsurface the path tracer does not draw (#245 by @houko).

### Changed

- `kiln mesh` also reports the material settings a `.glb` drops when it writes skinned or texture-mapped meshes, and no longer warns about the toon shading and outlines Kiln writes into a toon material's extras (#245 by @houko).
