### Added

- Carry `.blend` meshes' edge creases, bevel weights and sharp marks into the edge marks sidecar `kiln subdiv`, `kiln bevel` and `kiln edgesplit` read, and their UV seams into an edges file for `kiln uv -seams`, from `kiln convert` and `kiln import` and when those commands take a `.blend` file (#2801 by @houko)
- Write `.blend` meshes' underscore attributes of every type on the point, face and corner domains as glTF vertex attributes, as Blender's glTF exporter does with its Attributes option on, and their face sets and sculpt mask as `_FACE_SETS` and `_SCULPT_MASK` for `kiln mask -attr` (#2801 by @houko)
