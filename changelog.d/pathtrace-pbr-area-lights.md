### Fixed

- `-renderer pathtrace` and `kiln material` path-trace metals, clearcoat and glass with the rasterizer's metallic-roughness shading instead of black metal and opaque white glass, and light scenes with area lights, which they dropped, casting soft shadows from them (#116 by @houko).
- GLBs written with a UV unwrap, such as `kiln sculpt -unwrap-uv`, keep the lightmap unwrap as `TEXCOORD_1` instead of dropping it (#116 by @houko).
