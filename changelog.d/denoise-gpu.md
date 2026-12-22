### Changed

- `-denoise` runs on the GPU under `-device gpu`, or `auto` where there is a GPU with compute shaders, about eight times faster, and records where it ran as `denoiseDevice`; on the CPU its single-threaded passes now use every core, with the same pixels as before (#2865 by @houko)
