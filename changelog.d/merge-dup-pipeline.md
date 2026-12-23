### Added

- Lock open borders and set a per-level triangle floor in `kiln lodgen` with `-pin-boundaries`, `-min-tris` and `-prefix`. (#2780 by @houko)
- Keep the triangle or vertex order and tune the cache order in `kiln optimize` with `-cache`, `-fetch` and `-tune-cache`. (#2780 by @houko)
- Limit `kiln navmesh` to a height band with `-min-y` and `-max-y` and style its `-debug-mesh` overlay with `-debug-lift`, `-debug-color` and `-debug-material`. (#2780 by @houko)
- Fit oriented boxes and cylinders in `kiln hull` with `-mode obb` and `-mode cylinder`, choose the axis and tessellation with `-axis` and `-segments`, and report `meshVolume` and `tightness`. (#2780 by @houko)
- Read `kiln cage -offset` as a fraction of the diagonal with `-relative`, cap it with `-max-offset` and build cages for LODs. (#2780 by @houko)
- Set the weld tolerance of `kiln meshoutline` with `-weld-tol`. (#2780 by @houko)
- Keep source materials on blocks in `kiln voxelize` with `-keep-materials` and `-bevel`, and set `-voxel-size` for `.glb` and `.vox` outputs. (#2780 by @houko)
- Sweep built-in pipe paths in `kiln curve` with `-preset` and name and shade its material with `-material`, `-metallic` and `-roughness`. (#2780 by @houko)

### Removed

- `kiln meshlod`, merged into `kiln lodgen`. (#2780 by @houko)
- `kiln meshoptimize`, merged into `kiln optimize`. (#2780 by @houko)
- `kiln meshnavmesh`, merged into `kiln navmesh`. (#2780 by @houko)
- `kiln meshcollider` and `kiln collider`, merged into `kiln hull`. (#2780 by @houko)
- `kiln meshcage`, merged into `kiln cage`. (#2780 by @houko)
- `kiln outline3d`, merged into `kiln meshoutline`. (#2780 by @houko)
- `kiln meshvoxel`, merged into `kiln voxelize`. (#2780 by @houko)
- `kiln meshscatter`, merged into `kiln scatter`. (#2780 by @houko)
- `kiln meshpipe`, merged into `kiln curve`. (#2780 by @houko)
