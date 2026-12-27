### Fixed

- Draw the part `kiln kitbash` or `kiln assemble` attaches to a `socket_*` node, and the weapon of `kiln viewmodel -weapon`, which now hang beside the socket at its place, `extras.socket` offset included (#NUM by @houko)
- Draw a kitbash slot, assembly part or `kiln merge -keep-parts` file named like a socket, writing the node of `lamp-socket` as `lamp_socket` (#NUM by @houko)
- Refuse a `kiln pose reparent` that would hang a bone holding a mesh from a socket, naming the bone to use instead (#NUM by @houko)
- Warn about the meshes a model holds at or below a socket node, which are not drawn (#NUM by @houko)
