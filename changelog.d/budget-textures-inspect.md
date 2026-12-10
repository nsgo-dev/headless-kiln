### Added

- Add texture, vertex and draw-call limits to `kiln check` (`-max-verts`, `-max-draw-calls`, `-max-texture-size`, `-max-texture-mb`, `-max-texel-spread`) and the `-budget` presets, and `-pbr-ranges` warnings on implausible albedo and metalness (#188 by @houko).
- Report triangles, vertices, materials, draw calls, bones, morphs, textures with estimated GPU memory, and per-part texel density as `asset` in `kiln inspect`, including on model files (#188 by @houko).
- Record the render device, backend, adapter and `GOARCH` in `kiln sprite` atlases (#188 by @houko).

### Changed

- `-budget` presets now also limit vertices, draw calls and textures and warn on PBR value ranges (#188 by @houko).
