### Changed

- `-renderer pathtrace` under `-device auto`, the default, now traces on the CPU and says why in `deviceFallback`, because NSGo Game's GPU path tracer, ray queries included, ran 1.3 to 15 times slower than the CPU on an Apple M4 Pro; `-device gpu` still traces on the GPU (#PRNUM by @houko)
- `kiln bakemaps -device gpu` traces its rays with native ray queries on GPUs that have them, about twice as fast as its fragment-shader traversal on an Apple M4 Pro (#PRNUM by @houko)
