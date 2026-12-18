### Added

- Read Stanford `.ply` meshes, ASCII or binary, with their vertex colours, normals and UVs in `kiln convert`, `kiln import`, `kiln mesh` and every command that takes a model file, refusing point clouds with the reason (#2385 by @houko).
- Add `kiln gsplat`, which reports, crops, reorients (rotating spherical harmonics along), recentres and decimates 3D Gaussian splat captures in the INRIA `.ply` or antimatter15 `.splat` layout and writes either back (#2385 by @houko).
- Drop splat floaters with `kiln gsplat -min-opacity`, `-max-scale` and `-outliers` (#2385 by @houko).
- Turn a splat cloud into a closed, vertex-coloured `.glb` mesh with `kiln gsplat -mesh` (#2385 by @houko).
