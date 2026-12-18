### Added

- Add `kiln shape compress`, storing morph target deltas as glTF sparse accessors that keep only the vertices moved beyond `-tolerance`, optionally as `KHR_mesh_quantization` int16 or int8 within it, with per-target moved vertices, bytes and largest error; `kiln export -quantize` now quantizes morph deltas and `kiln glbbudget` reports what compressing them would save (#2370 by @houko).
