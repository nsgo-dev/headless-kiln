### Added

- `kiln animmirror -from-rest` turns each bone from its rest pose as its counterpart turns from its own, for a rig whose left and right bones' axes are not mirror images, `-map` pairs bones whose names do not and `-replace` overwrites an earlier result (#3502 by @houko)
- `kiln animconcat -anchor hips`, `left`, `right`, `auto` and `velocity` line two clips up by a rig's hips, a planted foot or the hips' speed, `-match` starts the next clip at its closest pose and `-replace` overwrites an earlier result (#3502 by @houko)
- `kiln animloop -mode stride` closes a rig's whole pose into a cycle with the speeds matched across the seam, keeping its travel and, with `-anchor`, a planted foot (#3502 by @houko)
- `kiln clip layer` holds a short overlay's last pose with `-hold`, loops it with `-repeat 0`, leaves its events out with `-overlay-events=false`, layers a `kiln animadd` delta with `-add-ref delta`, takes globs in `-mask` and a `-weight` up to 2 with `-mode add` (#3502 by @houko)
- `kiln fcurve -mod` takes `smooth`, `limits` and `envelope`, and `-mask` picks bones by body part (#3502 by @houko)
- `kiln audiobake -signal band` keys the amplitude of a band as Blender's Sound to Samples does, split over a row of nodes with `-bands` (#3502 by @houko)
- `kiln animfilter -collapse-constant` keeps two keys of a channel that never changes (#3502 by @houko)
- `kiln clip face -clip` bakes `-expressions` over an existing clip (#3502 by @houko)

### Changed

- `kiln animconcat` starts each clip where a travelling clip before it has carried the rig, so a walk joined to a run goes on; `-anchor none` keeps the clips where they are (#3502 by @houko)

### Removed

- Remove `kiln clip mirror`, merged into `kiln animmirror`, whose `-from-rest` writes the same poses (#3502 by @houko)
- Remove `kiln clip loop`, merged into `kiln animloop` as `-mode stride` (#3502 by @houko)
- Remove `kiln clip join`, merged into `kiln animconcat` (#3502 by @houko)
- Remove `kiln clip curve`, merged into `kiln fcurve` (#3502 by @houko)
- Remove `kiln animblend`, merged into `kiln clip layer` (#3502 by @houko)
- Remove the apply mode of `kiln animadd`, which only extracts a delta now: `kiln clip layer -mode add -add-ref delta` layers it (#3502 by @houko)
- Remove `kiln animstrip`, merged into `kiln animfilter`; its `-keep-clips` and `-drop-clips` are `kiln animcopy -clips` and `-exclude`, and its `-normalize-quats` is `kiln animquatfix` (#3502 by @houko)
- Remove `kiln soundbake`, merged into `kiln audiobake` (#3502 by @houko)

### Fixed

- `kiln animmirror` names the other foot or hand in a mirrored clip's events and swaps its left and right morph weights (#3502 by @houko)
- `kiln fcurve` repeats a clip's events in each cycle that `-mod cycles` adds (#3502 by @houko)
- `kiln animloop -cycles` carries the travel of `-keep-root-translation` on from cycle to cycle instead of jumping back (#3502 by @houko)
