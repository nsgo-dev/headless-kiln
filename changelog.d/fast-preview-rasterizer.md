### Added

- Add a pure-Go multi-core deferred tile preview rasterizer (`render.FastPreview`) with frustum, near-plane and backface culling, `Skin.JointMatrices` skinning, tangent-space normal-map perturbation, screen-space cavity accents and per-`GOARCH` deterministic pixels, wired via `-fast` into `kiln render`, `kiln frames`, `kiln views`, `kiln sculpt`, `kiln cad`, `kiln bakemaps` and `kiln assemble` (#61 by @oneo-me).
