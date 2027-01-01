### Added

- Add `-sheet` to `kiln clip tween`, `layer`, `graph` and `constrain`, as generated clips have it (#3716 by @houko)
- Fit a skeleton without writing a model with `kiln rig -o /dev/null`, for a look at its landmarks with `-json` or `-preview` (#3716 by @houko)
- Cut the members of a sculpt's `shells: member` group with `op: subtract` and `intersect` (#3716 by @houko)

### Changed

- Take one `kiln texture -auto -as` list for every part of a scene: a pair whose material a model lacks is a warning, or an error with `-strict` (#3716 by @houko)
- Build a sculpt's cover, band, beard or eye that stands before its body in the file right after that body, with a warning (#3716 by @houko)
- Lower the resolution of a sculpt's largest shells to the finest that fits the triangle limit, with a warning, instead of failing (#3716 by @houko)
- Bake a sculpt's maps at the next size that holds its UV charts, with a warning, when the size asked for does not (#3716 by @houko)
- Start the message of a failed `kiln cad`, `sculpt` or `assemble` with the file it did not write (#3716 by @houko)
- Take a folder in `kiln glbtex -o`, and point `-unpack`, `-pack` and `-out-dir` at the flag that does it (#3716 by @houko)
