### Added

- Add `kiln realize`, Blender's Realize Instances for `EXT_mesh_gpu_instancing` GLBs such as `kiln instancer -gltf` output: one node per instance sharing the mesh, so Kiln renders, bakes and merges every copy instead of dropping the extension (#2215 by @houko).
