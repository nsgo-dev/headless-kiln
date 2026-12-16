### Added

- Add `kiln meshdeform`, Blender's Mesh Deform modifier: a closed low-poly `-cage` binds the target with mean value coordinates and its `-deformed` copy moves it, reproducing affine cage moves exactly and extrapolating vertices outside the cage (counted in the report), with `-strength`, `-vgroup joint:<name>|color:<c>` limiting, recomputed normals that keep hard edges, and `-anim` baking the cage's glTF clip into per-frame morph targets and a weights clip (#2169 by @houko).
