### Changed

- `kiln render`, `kiln frames` and `kiln material` with `-renderer pathtrace -denoise` now denoise by a feature-guided first-order regression that keeps soft shadows and light falloff, cutting the error of a 4- or 16-sample render against a 1024-sample reference by about a third compared with the À-Trous filter, which `-denoise-filter atrous` still selects (#2750 by @houko)
