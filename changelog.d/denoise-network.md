### Changed

- `-denoise` filters path-traced pictures with a small network trained on kiln's own renders, which keeps textures, reflections and soft shadows sharp, without jagged edges or moire, and leaves far less noise and fewer blotches; `-denoise-filter regression` gives the old picture (#3687 by @houko)
- Path-traced pictures take their samples from a Sobol sequence and aim at the bright parts of the sky, on the CPU and the GPU, which leaves less noise at the same `-spp`; the same `-seed` gives other noise than before (#3687 by @houko)
