### Fixed

- Export OBJ, FBX, USD, DAE, `.map` and Bedrock models with their textures in place when a material reads them at the second UV set or through a `KHR_texture_transform`, and name in a warning the maps an FBX, USD or DAE file has no coordinates for (#3388 by @houko)
- Repaint, mask, cut and copy textures and UVs where the base colour is read in `project`, `decalstamp`, `damage`, `tintmask`, `cardfit` and `transfer` (#3388 by @houko)
- Keep the textures of a model that reads them at the second UV set when `lightmapuv`, `lightbake`, `uv -generate-uv2` and `-drop-uv2`, `unwrap` and `triplanar` `-channel 1`, `glbopt -strip-uv1`, `foliage`, `vat` and `clothsim -format vat` write or drop that set, and stop with an error when its maps need both (#3388 by @houko)
- Keep materials apart in `matops merge`, `glbopt` and `merge` when they differ only in a map's UV set, rotation or transform (#3388 by @houko)
