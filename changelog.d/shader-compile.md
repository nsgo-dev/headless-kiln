### Changed

- The first path-traced picture on an AMD GPU starts after a few seconds instead of up to a minute, as its shaders compile at least three times as fast (#3785 by @houko)

### Fixed

- Path-traced glass and liquids absorb light inside them, by their attenuation color and distance (#3785 by @houko)
- The preview of a model stays as sharp as its live frame after a drag or a spin on a computer without a GPU (#3785 by @houko)
