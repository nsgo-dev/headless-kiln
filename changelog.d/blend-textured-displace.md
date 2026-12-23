### Added

- `.blend` import evaluates Displace modifiers with a texture, procedural or an 8-bit or 16-bit PNG or JPEG image, through Local, Global, Object, bone and UV coordinates and every direction including RGB to XYZ, matching Blender (#3047 by @houko)

### Fixed

- `.blend` import samples a Vertex Weight modifier's mask texture by UV in the mesh's active UV map when the modifier names none, as Blender does, rather than the rendered one (#3047 by @houko)
