### Added

- `.blend` Geometry Nodes modifiers evaluate every function node, including Random Value and Hash Value with Blender's own numbers, and the shader math, mix, colour ramp, curve and procedural texture nodes geometry nodes share with materials (#2813 by @houko)

### Fixed

- `.blend` Float, Vector and RGB Curves nodes in materials extend their end slopes when the mapping is set to extrapolate, which kiln read from the wrong flag (#2813 by @houko)
