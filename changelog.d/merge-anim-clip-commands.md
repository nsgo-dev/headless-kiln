### Added

- `kiln animstat` gains the issues, gates and CI report of `kiln animaudit`: `-check-loop`, `-strict`, `-constant-tol`, `-warn-channel-keyframes`, `-report` and `-report-out`, with constant channels, root travel and the scale seam of each clip (#3476 by @houko)
- `kiln animrename -clip-map` takes a 0-based index for the old name, which also names a clip without one (#3476 by @houko)

### Changed

- `kiln animstat -require-loop` also fails a clip whose scale or morph weights end more than `-loop-pos-tol` from their start (#3476 by @houko)
- `kiln animstrip` leaves rotation keys as they are instead of making them unit length, which is `kiln animquatfix` (#3476 by @houko)
- `kiln animcopy -exclude` fails on a name or index the model has no clip for, as `-clips` does, instead of ignoring it (#3476 by @houko)
- `animtrim`, `animspeed` and `animsplit` are listed among the main commands of the Animate help group (#3476 by @houko)

### Removed

- Remove `kiln animclip`, whose operations are `kiln animtrim`, `animspeed`, `animreverse`, `animsplit -ranges`, `animrename -clip-map` and `animstat`, run one after the other (#3476 by @houko)
- Remove `kiln animaudit`, which is `kiln animstat`, where `-max-keys` is `-warn-channel-keyframes` and a file the glTF loader refuses fails without `-strict` too (#3476 by @houko)
- Remove `-keep-clips` and `-drop-clips` from `kiln animstrip`, which are `kiln animcopy -clips` and `-exclude` (#3476 by @houko)
- Remove `-normalize-quats` from `kiln animstrip`: run `kiln animquatfix` before it (#3476 by @houko)
