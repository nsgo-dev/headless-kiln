### Changed

- `kiln gen tex` has one kind for more materials: `rubbergrid` and `ribbedrubber` are now `rubbermat`, `linenweave` is `linen`, `circuitgold` is `circuitry`, `cobblestreet` is `cobblestone`, `dryearth` and `redclay` are `dirt` and `nebula` is `sky`, each drawing the same pixels under `-style`, and an old name exits 2 with the call to run (#3505 by @houko)
- `kiln gen tex tweedwool`, `paperwall` and `mosaicglass` are split by what they draw into `herringbone`, `houndstooth` and `tartan`, `wallpaper` and `paper`, and `stainedglass` and `glass`, with the same pixels (#3505 by @houko)
- The gym floor of `kiln gen tex trackrubber` is now `kiln gen tex rubbermat -style gym-tiles`, and the metal and hex sheets of `kiln gen tex pegboard` are `kiln gen tex perforatedmetal -style toolwall` and `hex-grille` (#3505 by @houko)
- `kiln gen kit` has one kit for each theme: `lumberyard` is now `sawmill`, `sushi` is `izakaya`, `caravan` is `bazaar`, `teahouse` is `pagoda`, `cyberbar` is `cyber`, `vineyard` is `winery` and `watermill` is `windmill`, each making the same models under `-type` (#3505 by @houko)
- `kiln gen kit scaffold` is now `kiln gen kit industrial` and `kiln gen kit colosseum` is `kiln gen kit forum`, which is what they make (#3505 by @houko)

### Fixed

- The summaries of `kiln gen tex fabric`, `camo`, `rust`, `skin`, `stone`, `gold`, `fur`, `gem`, `glass`, `grass` and `paper` say that they write one image instead of promising PBR maps (#3505 by @houko)
- The help of overlapping generators says which one to use: `kiln gen tex parquet` for patterned wood floors, `metalgrid` for see-through metal, and `kiln gen kit pagoda` and `kiln gen mesh colosseum` beside the `dojo` and `forum` kits (#3505 by @houko)
