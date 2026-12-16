### Added

- Add Blender-style rigid body constraints to `kiln rigidbody` (fixed, point, hinge, slider, piston, generic, generic spring and motor, with limits, breaking thresholds and disabled collisions) in a `constraints:` list of the bodies file, plus Blender's Connect as `-connect` to link touching shards with breakable constraints, and report constraint counts and breaks per frame (#2163 by @houko).
