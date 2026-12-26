### Added

- Add `-wind-colors` to `kiln gen mesh grass`, `bush`, `cable`, `armor -piece cape`, `sign -type war-banner` and `weather`, and `-moss-vcolor` to `kiln gen kit ruins`, which write the masks these used to carry in `COLOR_0` by default. (#3462 by @houko)

### Changed

- Write the wind, cloth-pin, drift and moss masks of grass, bushes, cables, capes, war banners, ruins, snow and falling leaves into `COLOR_0` only on request, so they come out in their material colours, also where `kiln gen kit biome`, `kiln gen kit island`, `kiln ecosystem` and terrain foliage place them; `kiln clothsim -pin vcolor` needs a cape made with `-wind-colors`, and `kiln gen kit ruins -moss` needs `-moss-vcolor`. (#3462 by @houko)
