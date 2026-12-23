### Changed

- `kiln mesh -target-tris` now budgets the whole model, shared among its mesh parts by their triangles as `-lods` counts and `-toon` already were, instead of giving each part the whole budget; a model of many materials, and `kiln character`'s `game.tris` on one, no longer keeps several times the triangles asked for (#3110 by @houko)
