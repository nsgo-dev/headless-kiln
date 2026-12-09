### Changed

- `-renderer pathtrace` draws normal, metallic-roughness, emissive and occlusion maps, alpha, skinned and morphed poses and `bake: off` lights as the rasterizer does, so it warns only about anisotropy, vertex colors and depth of field (#128 by @houko).
- `kiln export` writes a model's morph targets and its clips' morph weights instead of reporting them as `export-anim-dropped` (#128 by @houko).
- `kiln assets get` offers OpenEXR HDRIs as an `hdr` sky and warns only about EXR variants the sky cannot read, and models with spec-gloss materials load with a `model-material-converted` note (#128 by @houko).
