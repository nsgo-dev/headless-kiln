### Added

- Add `emissive` and `opacity` maps to `kiln bakemaps`, carried onto the low-poly material's emissive texture and alpha mode. (#N by @houko)

### Fixed

- Keep a skinned input's skeleton, inverse bind matrices and clips when `kiln bakemaps` decimates it without `-low`, and the clips of a `-low` mesh. (#N by @houko)
- Bake high-poly normal maps, occlusion maps, triplanar materials and KTX2 textures in `kiln bakemaps`, and warn about inputs it cannot carry. (#N by @houko)
- Warn when the `kiln bakemaps` UV charts cover under 30% of the atlas. (#N by @houko)
