### Fixed

- `kiln bakemaps -device gpu` and the GPU ambient-occlusion bakes find the CPU's hits on Macs with AMD GPUs, where the fragment-shader traversal missed every one (#3103 by @houko)
