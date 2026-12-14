### Added

- Add `kiln texhist`, computing per-channel RGBA and luminance histograms (min, max, mean, stddev, p01/p50/p99, clipping percentages), auditing PBR albedo textures against dielectric sRGB reflectance limits, detecting constant channels, and optionally writing PBR-clamped (`-fix-pbr`), auto-leveled (`-auto-levels`), or luminance-equalized (`-equalize`) PNG/JPEG outputs.
