### Added

- `kiln animcompress` gains `-channels` and, from `animdecimate`, `-error-space object` with `-shell`, `-tol` and `-bone-tol` (#2788 by @houko)
- `kiln animmirror` gains `-suffix` and `-swap-lr` (#2788 by @houko)
- `kiln rootmotion` gains `-all`, `-lock-x` and `-lock-z` (#2788 by @houko)
- `kiln animstat` gains `-require-clips` and `-max-total-keyframes`, and its JSON reports each clip's target nodes, largest channel and estimated bytes and the model's joint count (#2788 by @houko)
- `kiln animtrim` gains `-drop-others` and `-name` (#2788 by @houko)
- `kiln animloop` gains `-mode tail|symmetric|snap`, `-all`, `-keep-root-translation` and `-root-node` (#2788 by @houko)
- `kiln pose bake` gains `-recalc-normals` (#2788 by @houko)
- `kiln animcopy` takes 0-based indices and globs in `-clips` and `-exclude` and gains `-drop-empty` (#2788 by @houko)
- `kiln animfilter` gains `-drop-others`, `-zero-start` and `-strip-meshes`, and `-channels` takes `all` (#2788 by @houko)
- `-clip` takes a 0-based index in `kiln animspeed`, `animcompress`, `animmirror`, `rootmotion`, `animstat`, `animtrim`, `animoffset`, `animloop`, `animfilter` and `pose bake` (#2788 by @houko)

### Changed

- `kiln animmirror` keeps CUBICSPLINE tangents instead of sampling the clip as LINEAR (#2788 by @houko)
- `kiln animcopy` writes a model without clips when every clip is excluded instead of failing (#2788 by @houko)

### Removed

- Remove `kiln animspeedscale` (merged into `animspeed`), `animresamp`, `animdedup` and `animdecimate` (into `animcompress`), `animmirrorx` (into `animmirror`), `animrootmotion` (into `rootmotion`), `animinfo` (into `animstat`), `animcrop` (into `animtrim`), `animphase` (into `animoffset`), `animloopfix` (into `animloop`), `posebake` (into `pose bake`), `animdrop` (into `animcopy`) and `animextract` (into `animfilter`); running one fails with the command and flags to use instead (#2788 by @houko)
