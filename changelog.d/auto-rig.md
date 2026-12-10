### Added

- Add `kiln rig`, which fits a humanoid skeleton named for NSGo Game's humanoid roles to an unskinned mesh and weights it by geodesic voxel binding, with `-up`/`-front` orientation and `-landmark` overrides, so `kiln retarget` and `gltfClip` animate generated and imported characters (#178 by @houko).
- Report skins with unweighted vertices (`skin-vertex-unweighted`), weights shared by joints far apart in the hierarchy (`skin-weight-bleed`) and joints outside the mesh they bend (`skin-joint-outside`) (#178 by @houko).

### Changed

- A skinned vertex with no weight at all is `skin-vertex-unweighted` instead of `skin-weights-invalid` (#178 by @houko).
