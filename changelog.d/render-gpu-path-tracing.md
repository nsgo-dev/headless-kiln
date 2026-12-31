### Changed

- `-renderer pathtrace` traces on the GPU by default where it has ray queries, with the CPU's look and far less time (#3586 by @houko)
- Path-traced renders that need the CPU say what the GPU cannot draw in `deviceFallback` (#3586 by @houko)
- `-renderer pathtrace -device gpu` uses the CPU, with a warning, where the GPU has no ray queries (#3586 by @houko)

### Fixed

- Imported OBJ and PLY models with concave faces keep their outline, and Blender `.mtl` files bring their metallic and roughness, with NSGo Game at its current main (#3586 by @houko)
