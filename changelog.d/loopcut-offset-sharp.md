### Added

- Add `kiln loopcut -offset-sharp d` to insert holding loops `d` from every sharp quad edge (`-sharp-angle`, `-seams` for UV seams and material borders), so `subdiv -scheme catmull` keeps hard edges crisp (Blender Offset Edge Loops) (#2246 by @houko).

### Fixed

- Pair triangles into quads in a fixed order, so `kiln loopcut` and `kiln subdiv -scheme catmull` no longer give different output from run to run on meshes with near-equal quad candidates (#2246 by @houko).
