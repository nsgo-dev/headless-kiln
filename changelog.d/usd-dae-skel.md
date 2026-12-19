### Added

- Import UsdSkel skeletons, skin bindings and blend shapes from USD stages as glTF skins and morph targets, and their `SkelAnimation`s and time-sampled transforms as a clip (#N by @houko).
- Import Collada morph controllers as morph targets with their default weights, and morph weight animations as weight channels (#N by @houko).
- Accept USD and Collada models in `rig -transfer-weights`, `retarget -from`, `skinbind`, `dqs` and `corrective` (#N by @houko).
