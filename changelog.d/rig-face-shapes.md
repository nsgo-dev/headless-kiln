### Added

- `kiln rig -face-shapes arkit,visemes` adds ARKit's 52 blend shapes and the 15 visemes to the rigged character in the same run. (#2748 by @houko)
- `kiln rig -face-bones` takes `brows`, `cheeks` and `lips`, adding inner and outer brow, cheek, upper and lower lip and lip corner joints that take mirrored soft regions of the face, the lower lip under `Jaw`. (#2748 by @houko)

### Fixed

- `kiln mesh -add-shapes` and `kiln rig -face-shapes` place the mouth at the profile's notch that dips on both sides, so the hollow under an overhanging nose no longer passes for it and `jawOpen` opens the lips. (#2748 by @houko)
