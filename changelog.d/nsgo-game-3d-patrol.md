### Changed

- `kiln patrol -engine nsgo` writes a 3D NSGo Game scene whose guards walk their patrol loops on the navigation mesh `<level>.patrol.navmesh.yaml` it writes beside it, instead of a 2D scene with a ground plane (#3152 by @houko)
- Blender float4x4 attributes are imported as MAT4 vertex attributes instead of being reported and dropped (#3152 by @houko)
- Quart, quint and circ easings in imported animation curves become NSGo Game easings instead of baked keys (#3152 by @houko)
- `kiln terrain -foliage` rules accept slope and altitude ranges that end at 0, keeping a layer to flat or lowest ground, now that NSGo Game reads a limit of 0 as one (#3152 by @houko)

### Fixed

- A Blender material with a negative specular level or tint exports a specular colour of zero, which glTF loaders accept, instead of a negative one (#3152 by @houko)
- `kiln check` no longer reports skin-weight-bleed between two neighbouring hair chains that `kiln rig` blends across a lock of hair standing up between them (#3152 by @houko)
