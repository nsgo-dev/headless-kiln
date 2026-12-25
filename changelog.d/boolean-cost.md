### Fixed

- Booleans of large meshes, in CAD parts, the Boolean modifier and the Mesh Boolean node, no longer take time by the product of the two meshes' triangle counts (#3380 by @houko)
- `.blend` import leaves out and reports a Boolean whose cuts go through more than 8,388,608 face corners instead of running for hours (#3380 by @houko)
