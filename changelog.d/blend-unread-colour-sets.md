### Fixed

- `.blend` import keeps the colour attributes no material reads, as `COLOR_1` on over a white `COLOR_0`, and a mesh without materials keeps its render colour as `COLOR_0`, as Blender's exporter writes them (#3225 by @houko)
