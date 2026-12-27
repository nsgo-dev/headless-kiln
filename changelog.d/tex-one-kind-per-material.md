### Changed

- `kiln gen tex` has one kind for each material: `pinebark` is now `bark`, `wovenrattan` is `rattan`, `wovenburlap` is `burlap`, `fabricvelvet` is `velvet`, `iceglacier`, `icecrack` and `glacier` are `ice`, `mudcrack` is `crackedmud`, `gravelroad` is `gravel`, `brickherringbone` is `herringbone`, `wetcobble` is `cobblestreet`, `carbon` is `carbonfiber`, `damage` is `decal`, `matcap` is `shader`, `perlin` is `noise` and `ramp` is `gradient` with `-exponent` for its `-gamma`, each drawing the same pixels under new `-style`, `-species`, `-type` or `-finish` values, and an old name exits 2 with the call to run (#3482 by @houko)
- `kiln gen tex gradient -type radial` runs by distance from the centre, where the first stop now is, as `-type diamond` does; the sweep it drew is `-type angular`, `spherical` is `-type radial -invert` and `quadratic-sphere` is `-type quadratic-radial -invert` (#3482 by @houko)
- `kiln gen tex bake` is now `kiln texture -preset`, which gains its 16 materials, such as `asphalt`, `rust`, `snow`, `mud`, `marble` and `grass-ground`, with `-wear` and `-list` (#3482 by @houko)

### Added

- Add `-lut` to `kiln gen tex gradient`, which writes a lookup ramp whose first and last texels are the end stops, and `-type checker` and `grid` (#3482 by @houko)
- `-stops` of `kiln gen tex gradient` takes a position before or after the colour (#3482 by @houko)
