### Changed

- Merge a sculpt's parts whose materials draw alike once their maps bake into the shared atlas, so a fully baked sculpt is one primitive instead of one per declared material (#156 by @houko).
- Share identical materials across an assembly's parts and draw each `cad` part as one mesh with one primitive per material, with `mergeByMaterial: false` to keep its sub-part nodes; `examples/goblin` drops from 77 materials and 77 draw calls to 9 and 11 and passes `kiln check -budget hero`'s material limit (#156 by @houko).

### Fixed

- Keep the material names a `*.cad.yaml` declares in the `.glb` that `kiln cad` and `kiln assemble` write, and a sculpt's in an assembly, instead of `material_<n>` (#156 by @houko).
