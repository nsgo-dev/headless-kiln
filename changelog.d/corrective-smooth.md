### Added

- Add `kiln corrective`, Blender's Corrective Smooth (delta mush) for skinned models: smooths the skinned mesh with `-iterations`, `-factor` and `-smooth simple|length-weight`, re-adds rest detail stored per corner in local frames with `-scale`, `-rest original|bind`, `-pin-boundary`, `-only-smooth` and `-vgroup joint:<name>|color:<c>` limiting, freezing one `-clip`/`-time`/`-frame` or `-pose` into a static mesh or baking a whole clip with `-all` into per-frame morph targets and a weights channel that keep the skin (#2171 by @houko).
