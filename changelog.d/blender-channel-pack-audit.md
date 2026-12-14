### Added

- Add `kiln texaudit` to audit PNG, JPEG and embedded GLB textures for power-of-2 compliance, resolution caps, wasted opaque alpha channels and GPU VRAM budgets (`RGBA8`, `BC7`, `BC1`, `ASTC-4x4`, `ASTC-6x6` with optional mipmap chains), plus `-fix` batch downscaling and opaque alpha stripping.
