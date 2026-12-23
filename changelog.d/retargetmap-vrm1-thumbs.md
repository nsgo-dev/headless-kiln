### Fixed

- `kiln retargetmap` maps VRM 1.0's thumb bones (`thumbMetacarpal`, `thumbProximal`, `thumbDistal`), by name in either case or through the `VRMC_vrm` extension, to the proximal, intermediate and distal thumb, so `-to unity` renames them to `ThumbProximal`, `ThumbIntermediate` and `ThumbDistal` (#2969 by @houko)
