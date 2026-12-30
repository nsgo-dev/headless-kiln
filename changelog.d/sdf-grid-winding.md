### Fixed

- Faced the surfaces that the Grid to Mesh and Volume to Mesh nodes make of SDF grids in `.blend` files outwards instead of inside out (#3574 by @houko)
- Read the gaps of an SDF grid as outside, so Grid to Mesh with a Threshold above 0 makes no box around the surface (#3574 by @houko)
