### Changed

- Clip selectors such as `-clip`, `-clips`, `-clip-a`, `-overlay` and `-next` take a 0-based index wherever they take a clip name, in the `anim*` commands, `kiln clip` and the scene commands that play a clip (#3457 by @houko)
- `kiln animaudit -check-loop` uses the tolerance of `animstat` (0.001 m and 1 degree), so both give a clip the same verdict; `-loop-pos-tol` and `-loop-rot-tol` set another (#3457 by @houko)
- `kiln animstrip -drop-clips` and `-keep-clips` fail on a clip the model does not have instead of ignoring it (#3457 by @houko)
- `kiln animconcat -replace` replaces an existing clip of the output's name; dropping every other clip is `-only` (#3457 by @houko)

### Added

- `kiln animspeed` gains `-append`, `-name` and `-replace`, and `kiln animreverse` gains `-replace`, to write the result beside the source clip (#3457 by @houko)

### Removed

- Remove the crossfade of `kiln animblend`, which only mixes now and needs `-weight`: `-mode crossfade -blend-sec` is `kiln animconcat -clips a,b -blend-sec` (#3457 by @houko)
- Remove `-reverse` from `kiln animspeed`: run `kiln animreverse` (#3457 by @houko)
- Remove `kiln clip reverse` and `kiln clip retime`, which are `kiln animreverse` and `kiln animspeed`, with `kiln animtrim` for `-trim` (#3457 by @houko)

### Fixed

- `kiln animtrim` keeps CUBICSPLINE curves with their tangents instead of turning them into LINEAR keys (#3457 by @houko)
