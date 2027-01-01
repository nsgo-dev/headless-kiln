### Fixed

- Keep the walls of hollow bodies flat and bent shapes closer at deep levels of `kiln lodgen` and `kiln mesh -decimate` when a model has UVs but no texture, such as the body of `mesh chest` at 5 %, which folded along the borders of its UV charts (#3754 by @houko)
- Keep what a bent band lies on from showing through it at deep levels, and let a level take up to a fifth more triangles than asked where its bands would crumple, such as those over the lid of `mesh chest` (#3754 by @houko)
