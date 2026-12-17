### Changed

- Generate tangents with MikkTSpace, the algorithm Blender, Substance, Unreal and Unity bake against, in `kiln meshtangents`, `kiln meshtangent`, `kiln bakemaps` and the commands that regenerate tangents through the same shared helper (UV unwrap and pack, boolean, sculpt and projection bakes), so normal maps baked in Kiln or elsewhere decode without seams; curved meshes get new tangent directions (#2269 by @houko).

### Fixed

- Write glTF's tangent handedness from `kiln meshtangents` and `kiln meshtangent` (w = +1 for UVs laid out as glTF reads an image, -1 where mirrored), which they inverted relative to the tangents NSGo Game generates and bakes use, and from `kiln corrective`, which regenerated tangents with the inverted sign when it froze a pose (#2269 by @houko).
