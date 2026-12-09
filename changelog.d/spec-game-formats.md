### Added

- Add `material`, `animation`, `cutscene` and `reference` to `kiln spec`, `kiln schema` and the MCP format resources; the material reference lists every key, such as `transmission`, `ior` and `clearcoatRoughness`, and which ones `-renderer pathtrace` draws (#106 by @houko).
- Add `kiln init -template assembly`, a sculpt body and a CAD part with procedural PBR materials that `kiln assemble` builds into a `.glb` and a scene (#106 by @houko).
