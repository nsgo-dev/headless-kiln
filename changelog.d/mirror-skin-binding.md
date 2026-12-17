### Fixed

- `kiln mirror`, `meshmirror`, `symmetrize` and `meshsymmetry` bind the mirrored half of a skinned mesh to the opposite-side bones by default, so a mirrored left arm follows the right arm bones; copies on the seam keep their bones, `meshmirror` rebinds only copies mirrored across X, `-mirror-groups=false` keeps the old binding, and a skin without left/right bone pairs reports `mirror-bones-unpaired` (#2258 by @houko).
