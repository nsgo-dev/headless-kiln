### Added

- Add `kiln bvh`, Blender's Motion Capture (.bvh) export: write a skinned model's `-clip` from a `-root` joint with rest-pose offsets, End Sites at leaf tails, continuous Euler angles in the `-rotate-mode` order, optional `-root-transform-only`, `-unit`/`-scale`, `-fps` resampling and a `-start`/`-end` range, read back by kiln's own BVH parser within 1e-4 m (#2166 by @houko).
