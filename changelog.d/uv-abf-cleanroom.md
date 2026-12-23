### Changed

- `kiln uv -project abf` keeps sliver corners down to 1e-3 rad and caps corners at 179°, as Blender 5.2's Angle Based unwrap is observed to, and solves the angles to a tighter tolerance (#3038 by @houko)
