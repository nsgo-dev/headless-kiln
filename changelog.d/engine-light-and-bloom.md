### Fixed

- Path tracing and lightmap baking draw things a few millimetres to centimetres large without light leaking at their seams (#3650 by @houko)
- A scene lit by `sky: {kind: studio}` is lit by it in `kiln render -renderer pathtrace` and in lightmaps instead of standing in the dark (#3650 by @houko)
- A scene whose `glow` has a radius above 1.5 gets a smooth halo instead of a grid of dots (#3650 by @houko)
- The parts of an imported `.obj` hold only the vertices of their own material (#3650 by @houko)
