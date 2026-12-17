### Added

- Check lightmap UVs at a target resolution with `kiln meshuvcheck -lightmap-res` (`-min-gutter-px`, `-min-chart-px`, `-require-texel-snap`): per-mesh worst bilinear gutter, charts sharing texels, small charts, charts outside [0,1] and the smallest power-of-two resolution that keeps the gutter (#2311 by @houko).
- Gate lightmap UVs with `kiln check -lightmap-res [-min-gutter-px]`, reporting `lightmap-uv-*` diagnostics for a model's meshes or a scene's `lightmap: {static: true}` objects (#2311 by @houko).
