### Added

- Add `kiln texture -auto -wear`, which bares metal or wood along a painted model's edges, rubs the rest and dirties its crevices while every material keeps its colour (#3608 by @houko)
- Add `-textured` to every `kiln gen mesh` generator, giving the model its maps in the same command (#3608 by @houko)
- Add the texture pattern `solid`, which fills a layer's mask with its one value, and a `texture-layer-thin` warning for a masked layer that covers only part of it (#3608 by @houko)

### Changed

- Redraw the `cobblestone`, `planks`, `fabric`, `leather`, `scifi-hull`, `grass-ground`, `mud`, `mossy-bark` and `linen` texture presets with relief and detail that hold up from a metre away (#3608 by @houko)
- Size the detail of `kiln texture -auto` by the surface and the model, so paint on a small object no longer looks hammered, and draw planks only on the broad pieces of a wood material (#3608 by @houko)

### Fixed

- Make `edgeWear` and `creviceGrime` of a CAD or assembly material's texture show on the texture's own relief instead of doing nothing (#3608 by @houko)
