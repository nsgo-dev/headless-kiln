### Fixed

- `.blend` import bakes meshes whose Geometry Nodes, Boolean, Array, Shrinkwrap or other modifiers read an object with keyed vertices, UV maps or attributes, and Booleans whose collection's objects move (#3381 by @houko)
- `.blend` import reports a mesh of loose edges that changes over the scene's frames, which it leaves out (#3381 by @houko)
