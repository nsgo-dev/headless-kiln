### Added

- Add `materials.<name>.texture` on `*.cad.yaml` files to attach Kiln's deterministic procedural PBR surface presets (BaseColor, tangent-space Normal, packed ORM, and glTF tangents) directly to CAD parts (#2764)
- Warn with `pbr-duplicate-emissive` in `kiln check -pbr-ranges` (and `-budget` presets) when a material's emissive texture duplicates its base colour texture with a non-zero emissive factor
