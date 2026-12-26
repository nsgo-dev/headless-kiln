### Added

- Add `kiln check`'s `coplanar-overlap` warning for drawn primitives of a model (or a scene with `-coplanar`) that overlap in one plane and z-fight, and `-depth-layer` on `kiln decal` and `kiln gen mesh sign`, which writes the overlay material's glTF `extras.depthLayer` that NSGo Game orders coplanar draws by. (#2670 by @houko)
