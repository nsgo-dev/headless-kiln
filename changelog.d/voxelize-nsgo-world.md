### Added

- Add NSGo Game voxel world export to `kiln voxelize`: `-o world.voxel.yaml` writes a mesh's voxels, or a MagicaVoxel `.vox` cell for cell, as a `pkg/voxel` world with one block type per colour, glass and emitters mapped to transparent and emissive blocks, `-chunk-size`, `-voxel-size`, `-material-by kind` and `-nonsolid`, plus an NSGo material file per `materialId` carrying the colours. (#2577 by @houko)
