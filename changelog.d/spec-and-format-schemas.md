### Added

- Add `kiln spec [cad|sculpt|assembly|scene]`, a compact language reference of each authoring format generated from its parser's tables. (#96 by @houko)
- Let `kiln schema` write the JSON Schema of `cad`, `sculpt` and `assembly` files besides the default scene schema. (#96 by @houko)
- Serve each format's spec and schema as `kiln://spec/<format>` and `kiln://schema/<format>` resources in `kiln mcp`. (#96 by @houko)
