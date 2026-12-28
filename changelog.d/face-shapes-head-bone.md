### Fixed

- `kiln mesh -add-shapes`, `kiln rig -face-shapes` and `kiln morph` find the face of a skinned character without a neck on the vertices its head bone carries, facing the way its skeleton faces, instead of on its body. (#3524 by @houko)
- `kiln mesh -add-shapes`, `kiln rig -face-shapes` and `kiln shape check` warn with `shape-off-head` when a face or its shapes lie off the head bone's part of the mesh, and with `shape-deltas` when shapes move nothing, naming them. (#3524 by @houko)
