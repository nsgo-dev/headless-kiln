### Added

- Add `-mode shear` with `-shear-axis` and `-pivot min` to `kiln bend` (#2792 by @houko).
- Add `-limits` with `-limit-axis` to `kiln cast`, `wave`, `displace` and `meshinflate`, and `-keep-grounded` to them and `kiln bend` (#2792 by @houko).
- Let `kiln meshinflate` read scenes and write every mesh format (#2792 by @houko).
- Add `-scheme poke` and `-poke-offset` to `kiln subdiv` (#2792 by @houko).
- Add `-fix-nan` and `-fix-tangents` to `kiln meshclean` (#2792 by @houko).
- Add `-mode hemisphere`, `-up-bias` and `-center bounds` to `kiln normaledit` (#2792 by @houko).
- Add `-smooth`, `-invert`, `-solid-base`, `-albedo` and `-roughness` to `kiln gen mesh grid` (#2792 by @houko).
- Add `-channel 1` packing and `-keep-scale` to `kiln uv -pack` (#2792 by @houko).
- Add `-uv-scale` to `kiln gen kit arch` (#2792 by @houko).
- Add `-margin`, `-density`, `-repair`, `-fbx-smoothing` and `-format` to `kiln destruct` (#2792 by @houko).
- Add `-warmup`, `-pin bottom|vcolor|auto`, `-format vat|abc`, `-out-dir`, `-simbones`, `-body`, `-clip` and `-pin-joint` to `kiln clothsim` (#2792 by @houko).
- Add `-hair-mask` and up to 64 shells to `kiln fur` (#2792 by @houko).

### Changed

- Rename `kiln texquant`, `texchan`, `texcurv`, `texrough` and `texseam` to `kiln texquantize`, `texchannel`, `texcurvature`, `texroughness` and `texseamless` (#2792 by @houko).
- Make `kiln uv -pack -channel 1` pack UV1 instead of UV0 (#2792 by @houko).
- Require `-from` in `kiln transfer` (#2792 by @houko).

### Fixed

- Keep morph targets when `kiln meshnormal` splits vertices, and flip their normals in `kiln meshflip -mode flip` (#2792 by @houko).

### Removed

- Remove `kiln deform` and `kiln meshshear`, merged into `kiln bend`, `cast`, `wave`, `displace` and `meshinflate` (#2792 by @houko).
- Remove `kiln topo`, merged into `kiln subdiv`, `meshnormal` and `meshflip` (#2792 by @houko).
- Remove `kiln meshnormalize`, merged into `kiln meshclean` (#2792 by @houko).
- Remove `kiln heightmap`, merged into `kiln gen mesh grid` (#2792 by @houko).
- Remove `kiln meshuvpack`, merged into `kiln uv -pack` (#2792 by @houko).
- Remove `kiln meshwall`, merged into `kiln gen kit arch` (#2792 by @houko).
- Remove `kiln fracture`, merged into `kiln destruct` (#2792 by @houko).
- Remove `kiln clothbake`, merged into `kiln clothsim` (#2792 by @houko).
- Remove `-from-sphere`, `-from-bounds`, `-from-radial`, `-from-hemisphere`, `-center` and `-up-bias` from `kiln transfer`, now done by `kiln normaledit` (#2792 by @houko).
- Remove `kiln gen mesh haircard -mode fur-shells`, now done by `kiln fur -hair-mask` (#2792 by @houko).
