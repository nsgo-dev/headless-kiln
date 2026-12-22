### Fixed

- `kiln normaledit -mode radial` with `-target` or `-center` and no `-size` points normals straight away from the target, as Blender's Normal Edit does, instead of along the bounding-box ellipsoid it uses without a target (#2853 by @houko)
