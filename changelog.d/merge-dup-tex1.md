### Added

- Add the `sweetie16`, `sepia`, `1bit`, `grayscale`, `levels` and `#RRGGBB`-list palettes, the `bayer2`, `atkinson`, `stucki` and `sierra-lite` dithers and `-levels`, `-serpentine`, `-pixel-size`, `-binary-alpha`, `-alpha-threshold` and `-alpha-dither` to `kiln texquant` (#2787 by @houko).
- Add `-fail-on-diff`, a labelled A | B | DIFF image with `-visual panel` and the `diffBBox` of the changed pixels to `kiln texdiff` (#2787 by @houko).
- Add per-channel `-r`, `-g`, `-b` and `-a` expressions, `-invert` and `-linear` to `kiln texchan` (#2787 by @houko).
- Add `-multi-scale`, `-blur` and `-invert` to `kiln texcurv` (#2787 by @houko).
- Add `-mode waves`, negative `-strength`, up to 8 `-octaves` and 4096-pixel maps to `kiln gen tex flow` (#2787 by @houko).
- Add the `tundra` biome, `-wrap` and a single splatmap written with `-o` to `kiln splat` (#2787 by @houko).
- Add `-sharpness`, `-high-pass`, `-double-size`, `-center-seam` and `-mode offset` with `-shift-x`, `-shift-y`, `-px-x` and `-px-y` to `kiln texseam` (#2787 by @houko).
- Add `-preset` and JPEG output to `kiln texrough` (#2787 by @houko).
- Add `-octaves`, `-normalize` and 4096-pixel maps to `kiln gen tex voronoi` (#2787 by @houko).
- Add the `zoom`, `spin`, `highpass` and `laplacian` modes, `-samples`, `-strength`, `-center-x`, `-center-y`, `-iterations`, `-premultiply`, `-sigma-space` and `-luma-only` to `kiln texblur` (#2787 by @houko).
- Add `-manifest` to `kiln texmip` (#2787 by @houko).

### Removed

- Remove `kiln texquantize`, `kiln texposter` and `kiln texdither`, merged into `kiln texquant` (#2787 by @houko).
- Remove `kiln diff`, merged into `kiln texdiff` (#2787 by @houko).
- Remove `kiln texchannel` and `kiln texinvert`, merged into `kiln texchan` (#2787 by @houko).
- Remove `kiln texcurvature`, merged into `kiln texcurv` (#2787 by @houko).
- Remove `kiln texflowmap`, merged into `kiln gen tex flow` (#2787 by @houko).
- Remove `kiln texsplat` and `kiln texsplatmap`, merged into `kiln splat` (#2787 by @houko).
- Remove `kiln texseamless` and `kiln texwrap`, merged into `kiln texseam` (#2787 by @houko).
- Remove `kiln texroughness`, merged into `kiln texrough` (#2787 by @houko).
- Remove `kiln texworley`, merged into `kiln gen tex voronoi` (#2787 by @houko).
- Remove `kiln texblur2d`, `kiln texbilateral` and `kiln texsharpen`, merged into `kiln texblur` (#2787 by @houko).
- Remove `kiln texpad` and `kiln texbleed`, merged into `kiln dilate` (#2787 by @houko).
- Remove `kiln mipchain`, merged into `kiln texmip` (#2787 by @houko).
