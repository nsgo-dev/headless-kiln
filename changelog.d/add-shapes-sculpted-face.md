### Fixed

- `kiln mesh -add-shapes vrm` and `arkit` find the face of a rigged sculpt painted in vertex colours, as `examples/sculpt/anime-figure.sculpt.yaml` paints it, past an ahoge, bangs and hair framing the eyes, and warn with `shape-painted-face` when arkit or visemes move a painted face without vrm. (#2559 by @houko)
