### Added

- Add `kiln normaledit`, a Blender-style Normal Edit modifier writing radial (ellipsoid around the object origin, `-offset`, `-center` or a `-target` node, sized by `-size` or the bounds) or directional (toward the target, or `-parallel`) custom normals, mixed by `-mix copy|add|subtract|multiply`, `-mix-factor`, `-mix-limit` in degrees and a `-vgroup` joint or COLOR_0 channel, flipping faces or, with `-no-polynors`, normals that face away from their triangles (#2173 by @houko).
