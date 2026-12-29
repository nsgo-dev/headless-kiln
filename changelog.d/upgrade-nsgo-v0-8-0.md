### Changed

- Build `kiln`, `kiln-preview` and the Go library on NSGo v0.8.0 and the NSGo Game commit that requires it (#3549 by @oneo-me)
- Accept theme tokens such as `core.ColorSurface` as the backdrop of a live `pkg/modelview` view (#3549 by @oneo-me)

### Fixed

- Trace `kiln bake`, `bakemaps`, `cad` and `vcolor` with ray queries again under `-device gpu` on Windows and Linux (#3549 by @oneo-me)
- Bake maps on the CPU under `-device auto` instead of crashing when the GPU runs out of memory (#3549 by @oneo-me)
