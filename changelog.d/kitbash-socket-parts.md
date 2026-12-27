### Fixed

- Draw the part `kiln kitbash` or `kiln assemble` attaches to a `socket_*` node, and the weapon of `kiln viewmodel -weapon`, which now hang beside the socket at its place, `extras.socket` offset included (#3519 by @houko)
- Draw a kitbash slot, assembly part or `kiln merge -keep-parts` file named like a socket, writing the node of `lamp-socket` as `lamp_socket` (#3519 by @houko)
- Refuse a `kiln pose reparent` that would hang a bone holding a mesh from a socket, naming the bone to use instead (#3519 by @houko)
- Draw every object `kiln convert` reads from an .obj, .stl, .3mf, .vox or .map, writing one named like a socket, such as `socket_plate`, as `socket-plate` (#3519 by @houko)
- Warn in `kiln convert` about the meshes an .fbx, .usd, .dae, .abc, .blend, .vrm or glTF file holds at or below a socket node (#3519 by @houko)
- Warn about the meshes a model holds at or below a socket node, which are not drawn (#3519 by @houko)
