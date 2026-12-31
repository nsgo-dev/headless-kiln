### Added

- Stood model files on a seamless studio floor with one soft shadow, contact darkening and shaded creases in `kiln render`, `frames` and `turntable`, the same under the rasterizer and the path tracer; `-studio-floor=false` leaves the plain backdrop (#3606 by @houko)
- Added `-studio-preset` to `kiln turntable` (#3606 by @houko)

### Changed

- Fitted `-frame-object` and the clips of model files to what the camera sees of them in all their poses, so that they fill the frame before a camera that stands still (#3606 by @houko)
- Drew one soft shadow under a model with `-shadow-catcher` instead of one hard shadow for every light (#3606 by @houko)
- Denoised path-traced pictures of model files under the studio lights unless `-denoise=false`, and took 256 samples a pixel for them on a GPU unless `-spp` says otherwise (#3606 by @houko)

### Fixed

- Lit model files under `-renderer pathtrace` by the studio's softbox room instead of leaving them before black (#3606 by @houko)
