### Changed

- `kiln gen mesh flag -engine nsgo` simulates the flag's own cloth mesh as an NSGo Game `cloth3d` mesh cloth, pinned by a `_MAX_DISTANCE` attribute it adds to the `.glb`, so pennants, banners and standards move as their own shape, and blows it with aerodynamic drag, lift and seeded gusts and a damping set by the style, so it keeps fluttering instead of settling (#3284 by @houko).
