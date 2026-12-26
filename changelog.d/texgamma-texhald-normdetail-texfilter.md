### Changed

- Take exposure in stops, Rec.709 input, `-preserve-alpha` and JPEG output in `kiln texsrgb`, Hald CLUTs and strips of 4 to 64 colours a side in `kiln texlut`, and per-axis tiling, offsets, the `additive` method and `-preserve-alpha` in `kiln texnormalblend` (#3440 by @houko)

### Removed

- Remove `kiln texgamma`, merged into `kiln texsrgb`, `kiln texhald` into `kiln texlut`, `kiln normdetail` into `kiln texnormalblend`, and `kiln texfilter` into `kiln texblur` and the commands of its other operations (#3440 by @houko)
