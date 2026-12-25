### Changed

- `kiln tilemap3d -format gridmap` writes cells whose flips mirror a kit piece at NSGo Game's mirrored grid map orientations instead of adding `_mirror` library items, and sets the scene's `gridMapColliders` (`boxes`, or `mesh` with `collision: mesh`) so NSGo Game builds the kit pieces' colliders without game code, putting pieces whose rule sets `collide: false` in a second grid map without them (#3290 by @houko)
- `kiln tilemap3d -format gridmap` and `kiln wfc -format gridmap` write each mesh library item as a top node whose child nodes place its pieces, so a piece's meshes and materials are stored once however many items use it (#3290 by @houko)
