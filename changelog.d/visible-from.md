### Added

- Add `-visible-from` to `kiln mesh`, `kiln hlod` and `kiln lodgen`: remove the triangles no viewpoint sees, from the scene's cameras, points, the floors of a navigation mesh or those `kiln playbounds` reaches, or a ground plane, with the kept and removed triangles and removed area in `-json`. (#2480 by @houko)
