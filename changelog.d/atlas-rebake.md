### Added

- Add `kiln atlas -mode rebake`, which unwraps one fresh UV0 over the joined parts and bakes each texel through the original UVs and sampler so tiling materials repeat instead of smearing (#2292 by @houko).
- Add `kiln atlas -maps +emissive,opacity` for emissive and opacity atlases and `-keep-skins` to join skinned parts that share a skeleton, keeping their skin and clips (#2292 by @houko).
