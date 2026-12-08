### Added

- Add flow-aligned sculpt detail: `flow` and `stretch` orient a detail layer's pattern along a tube, an axis or away from a point, so scales, feathers and ribs follow the form instead of reading as grain. (#73 by @houko)
- Add `sharpWith` to sculpt parts for crisp seams against chosen neighbours while blending with the rest. (#73 by @houko)
- Add `kiln compare -suggest` and `kiln fit -auto`, which derive `-vary` flags from the parts each compare region points at (sculpts only). (#73 by @houko)
- Pair mirror-image regions of a mirrored sculpt in `kiln compare` and mark each part's side. (#73 by @houko)
- Report evaluations per second from `kiln fit`. (#73 by @houko)
- Add `kiln reference` to turn a concept sheet into per-view reference masks for `kiln compare` and `kiln fit`. (#73 by @houko)

### Changed

- Size the automatic sculpt normal map for small parts, and warn when a detail layer gets too few texels to show. (#73 by @houko)

### Fixed

- Trace sculpt silhouettes in `kiln compare` and `kiln fit` through steep detail using the field's Lipschitz bound, so thin crests no longer drop out of the outline. (#73 by @houko)
