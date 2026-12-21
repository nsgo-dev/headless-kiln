### Added

- Add `kiln edgemark`, which sets crease, bevel weight and sharp marks on edges picked by edge list, material or vertex group boundary, UV seam or dihedral angle range in a `<model>.edgemarks.json` sidecar that `kiln subdiv` (full and semi-sharp Catmull-Clark and Loop creases), `kiln bevel -weights` (only weighted edges, width scaled by weight) and `kiln edgesplit` (sharp edges split) honour and carry onto their output (#2751 by @houko)
