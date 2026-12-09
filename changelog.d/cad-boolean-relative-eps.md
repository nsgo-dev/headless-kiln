### Fixed

- CAD booleans and the watertightness check scale their tolerances with the operands, so a part modelled in metres, such as a small plate with drilled holes, no longer comes out non-manifold where the same part in millimetres was fine (#PRNUM by @houko).
