### Added

- `.blend` import evaluates the Smooth by Angle node group (Shade Auto Smooth) without a geometry nodes warning, and the Triangulate, Normal Edit, Weighted Normal, Vertex Weight Edit, Mix and Proximity, Mask, Data Transfer (vertex groups, sharp edges, flat faces, UV maps and corner colours), UV Project and UV Warp modifiers, matching the meshes, normals, weights and UVs Blender evaluates (#2799 by @houko)

### Fixed

- `.blend` import draws quads on the diagonal Blender draws them on, 0-2 unless that folds the quad, and no longer warns about the essentials library Blender 5 packs the Smooth by Angle asset from (#2799 by @houko)
