### Added

- Add `kiln smokesim -device gpu|auto`: step the gas on NSGo Game's GPU solver within 1e-5 of the default `-device cpu`'s grids, 1.3 to 2 times faster on Apple GPUs, with fire, motion vectors, emitter velocity and turbulence kept on the CPU, where `auto` falls back and records why (#3176 by @houko)
