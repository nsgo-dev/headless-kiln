### Added

- `kiln sculpt -device gpu|auto` samples the signed-distance field and places the mesh's vertices with compute shaders on the GPU, about 3x faster end to end on a large sculpt, while `cpu` stays the default and the bit-exact reference (#2872 by @houko)
