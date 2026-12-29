### Changed

- `kiln rigik -lock-feet` and `kiln animtraj` measure a foot's contact height from where its ankle stands at rest rather than from the floor, and `rigik`'s `-height-thresh` defaults to 0.04 (#3557 by @houko)
- `kiln ikchain` takes a tip bone's head for its effector when the tip has no child and its rig does not point along its bones (#3557 by @houko)
- `kiln animmerge` names a clip whose name is taken `<file>_<clip>` when its file holds several clips (#3557 by @houko)
- `kiln spring` reports the seam a looping bake closed, and warns with `loop-seam` when it is given `-loop` and the clip does not repeat (#3557 by @houko)

### Fixed

- `kiln bvh` keeps the last frame of a clip whose length is not exact in float32, and `kiln sprite`, `kiln frames` and other tools that loop or sample a clip count its frames whole (#3557 by @houko)
- `kiln bvh` ends feet on the floor and other leaf bones along the limb, so a clip retargeted through the `.bvh` travels as far as one retargeted from the `.glb` (#3557 by @houko)
- `kiln rigik` warns with `no-foot-contact` when it finds no planted foot to hold (#3557 by @houko)
- `kiln rigik -lock-feet` and `kiln retarget -ik feet` keep a looping clip closed (#3557 by @houko)
- `kiln rigik -lock-feet` no longer presses the toe of a foot that rolls off its heel through the floor (#3557 by @houko)
- `kiln spring -loop` closes the loop of a clip that travels (#3557 by @houko)
- `kiln rig -template quadruped` no longer follows a hind leg into the belly, which put one hip out of place and sent the gait sideways, and warns when left and right hips or shoulders do not mirror (#3557 by @houko)
- Leaf bones of `kiln ikchain`, `kiln splineik`, `kiln bbone` and `kiln helperbone` end along the limb on a rig that keeps the world's axes (#3557 by @houko)
- `kiln animstat` reports the root's travel after `kiln rootmotion -mode extract` (#3557 by @houko)
- `kiln frames` with a named view keeps a clip that moves by morph targets in the picture (#3557 by @houko)
- `kiln clip pair` says that the two rigs differ in height when that is why the hands cannot reach (#3557 by @houko)
- `kiln animtraj -o traj.csv` writes a CSV table without `-format csv`, and refuses a `-format` that contradicts the extension (#3557 by @houko)
