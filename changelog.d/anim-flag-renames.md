### Changed

- Rename animation and physics flags to the names their siblings use, each old name answering with its new one: `animclip -keep-source`, `animsplit -keep-source`, `animmirror -keep-original` and `animmerge -keep-base-clips` are `-append`; `animconcat -replace`, which drops every other clip, is `-only`; `animsnap -dedup` is `-merge-keys`; `retargetmap -map` is `-pair-map` and `-bonemap` is `-map-out`, as on `rig`; `softbody -impulse` is `-velocity` and `-drop` is `-drop-height`; `settle -restitution` is `-bounciness` (#3081 by @houko)
- `animcopy -dedup` defaults to true, as on `animrename`, so duplicate output clip names get `_2`, `_3` suffixes instead of failing (#3081 by @houko)
