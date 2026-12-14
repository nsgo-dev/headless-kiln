### Added

- Add `kiln voxelize` (`author.VoxelizeScene`, `author.VoxelizeBuilt`, `author.EncodeVoxelGLB`) to convert 3D meshes into greedy-meshed voxel art with sampled material/vertex colors, optional solid interior flood-fill (`-solid`), deterministic median-cut + k-means palette quantization (`-palette`), and 4-neighbor corner ambient occlusion (`-baked-ao`).
