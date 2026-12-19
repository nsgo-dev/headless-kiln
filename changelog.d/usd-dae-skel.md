### Added

- Import UsdSkel skeletons, skin bindings and blend shapes from USD stages as glTF skins and morph targets, and their `SkelAnimation`s and time-sampled transforms as a clip (#2461 by @houko).
- Import Collada morph controllers as morph targets with their default weights, and morph weight animations as weight channels (#2461 by @houko).
- Accept USD and Collada models in `rig -transfer-weights`, `retarget -from`, `skinbind`, `dqs` and `corrective` (#2461 by @houko).
