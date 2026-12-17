### Added

- Add `kiln haircard`, `scene.BuildHairCards`, and `scene.BuildFurShells` for generating layered game hair-card strips (with custom head `surfaceBVH` conforming and canopy-blended normals) and concentric real-time fur-shell layers with quadratic gravity droop, writing their shader masks (root-to-tip, strand ID and root AO for cards; height, taper and root AO for shells) to a `_HAIR_MASK` vertex attribute so `COLOR_0` does not darken or tint them.
