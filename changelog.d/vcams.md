### Added

- Add `kiln vcams`: split a 3D scene or level model, or a Tiled or LDtk map, into camera zones (zone objects, walkable regions or a grid) and give each an NSGo Game `vcam` fitted to the zone's walkable bounds, a confiner box keeping the view inside it and a `vcam_trigger` volume that blends to it, as Cinemachine's per-room virtual cameras and Unreal's camera volumes do, with warnings for zones the camera cannot fit, tied triggers and zones no trigger reaches, a walk through NSGo Game's vcam system and a top-down preview. (#2596 by @houko)
