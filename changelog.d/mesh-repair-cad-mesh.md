### Added

- `kiln mesh -repair` welds, cleans, orients and closes an imported mesh before the other modifiers, so an open download can be exported to STEP or pass `check -print` (#126 by @houko).
- A CAD part can be `primitive: mesh` with a `.stl`, `.obj`, `.glb` or `.gltf` `file` and an optional `repair`, so booleans can drill or cut imported models (#126 by @houko).
