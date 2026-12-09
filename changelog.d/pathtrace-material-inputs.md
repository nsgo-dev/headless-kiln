### Fixed

- `-renderer pathtrace` and `kiln material` draw vertex colors, unlit and triplanar materials, texture filtering and wrapping, and KTX2 textures as the rasterizer does. Mirrored meshes no longer render inside out, normal-mapped metal no longer shows black patches, and the vertex-colors path tracer warning is gone (#136 by @houko).
