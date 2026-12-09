### Added

- Add `-print fdm|sla|sls` to `kiln check` and `kiln inspect` for 3D printability: watertightness, support area, bridges, walls, holes, pins, part clearances and build volume against built-in process limits with flag overrides, an automatic least-support orientation and a `-print-heatmap` render (#93 by @houko).
- Let `kiln check` and `kiln inspect` measure imported `.glb`, `.gltf`, `.obj` and `.stl` models (#93 by @houko).
