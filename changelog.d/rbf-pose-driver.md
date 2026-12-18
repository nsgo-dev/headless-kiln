### Added

- Add RBF pose drivers to `kiln driver` (`-rbf`), which interpolate corrective morph weights and helper bone channels between target poses of joints with a Gaussian kernel, bake them into a clip, store them in `extras.kiln_rbf` and export solver data with `-rbf-json` and an Unreal Pose Driver setup with `-unreal` (#2392 by @houko).
