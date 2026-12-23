### Fixed

- Fix `kiln mesh -target-tris` budgeting each mesh part rather than the whole model, so a many-material model, and `kiln character`'s `game.tris` on one, kept several times the budget; the budget is now shared among the parts by their triangles, as `-lods` counts and `-toon` already were (#3080 by @houko)
