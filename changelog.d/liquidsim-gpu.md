### Added

- `kiln liquidsim -device gpu|auto` runs the FLIP solver's substeps in compute shaders on the GPU, about 10x faster on a 64-cell dam break, with `cpu` still the default and the bit-exact reference; the CPU solver also meshes each frame on every core (#2884 by @houko)
