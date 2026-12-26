### Added

- Add `kiln tree -wind-colors`, which writes the wind weights a tree used to carry in `COLOR_0` by default. (#3437 by @houko)

### Changed

- Write wind and moss masks into `COLOR_0` only on request: `kiln tree`, `kiln gen mesh tree`, `flag` and `billboard` need `-wind-colors`, `kiln rock` needs `-moss-vcolor`, and `kiln gen kit biome`, `kiln gen kit island`, `kiln ecosystem` and terrain foliage place rocks and trees without them, since viewers multiply `COLOR_0` into the base colour and drew the masks as green rocks and dark crowns. (#3437 by @houko)
