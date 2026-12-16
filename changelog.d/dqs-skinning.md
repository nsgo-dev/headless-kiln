### Added

- Add `kiln dqs`, Blender's Armature modifier Preserve Volume (dual quaternion skinning with joint scale blended as matrices apart from rotation) for skinned models: freezes one `-clip`/`-time`/`-frame` or `-pose` into a static mesh or bakes a whole clip with `-all` into per-frame morph targets on top of linear blend skinning so any glTF engine keeps twisted and bent joints' volume, with `-mix` and `-vgroup joint:<name>|color:<c>` limiting (#2184 by @houko).
