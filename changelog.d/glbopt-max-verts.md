### Added

- Split primitives over `kiln glbopt -max-verts` (default 65535) into spatially coherent primitives of the same mesh, keeping attributes, skins and morph targets, so every primitive takes 16-bit indices for WebGL1 and mobile targets (#2253 by @houko).
