### Added

- Add `-mode shear` with `-shear-axis` and `-pivot min` to `kiln bend` (#PRNUM by @houko).
- Add `-limits` with `-limit-axis` to `kiln cast`, `wave`, `displace` and `meshinflate`, and `-keep-grounded` to them and `kiln bend` (#PRNUM by @houko).
- Let `kiln meshinflate` read scenes and write every mesh format (#PRNUM by @houko).
- Add `-scheme poke` and `-poke-offset` to `kiln subdiv` (#PRNUM by @houko).
- Add `-fix-nan` and `-fix-tangents` to `kiln meshclean` (#PRNUM by @houko).
- Add `-mode hemisphere`, `-up-bias` and `-center bounds` to `kiln normaledit` (#PRNUM by @houko).
- Add `-smooth`, `-invert`, `-solid-base`, `-albedo` and `-roughness` to `kiln meshgrid` (#PRNUM by @houko).
- Add `-channel 1` packing and `-keep-scale` to `kiln uv -pack` (#PRNUM by @houko).
- Add `-uv-scale` to `kiln arch` (#PRNUM by @houko).
- Add `-margin`, `-density`, `-repair`, `-fbx-smoothing` and `-format` to `kiln destruct` (#PRNUM by @houko).
- Add `-warmup`, `-pin bottom|vcolor|auto`, `-format vat|abc`, `-out-dir`, `-simbones`, `-body`, `-clip` and `-pin-joint` to `kiln clothsim` (#PRNUM by @houko).
- Add `-hair-mask` and up to 64 shells to `kiln fur` (#PRNUM by @houko).

### Changed

- Rename `kiln texquant`, `texchan`, `texcurv`, `texrough` and `texseam` to `kiln texquantize`, `texchannel`, `texcurvature`, `texroughness` and `texseamless` (#PRNUM by @houko).
- Make `kiln uv -pack -channel 1` pack UV1 instead of UV0 (#PRNUM by @houko).
- Require `-from` in `kiln transfer` (#PRNUM by @houko).

### Fixed

- Keep morph targets when `kiln meshnormal` splits vertices, and flip their normals in `kiln meshflip -mode flip` (#PRNUM by @houko).

### Removed

- Remove `kiln deform` and `kiln meshshear`, merged into `kiln bend`, `cast`, `wave`, `displace` and `meshinflate` (#PRNUM by @houko).
- Remove `kiln topo`, merged into `kiln subdiv`, `meshnormal` and `meshflip` (#PRNUM by @houko).
- Remove `kiln meshnormalize`, merged into `kiln meshclean` (#PRNUM by @houko).
- Remove `kiln heightmap`, merged into `kiln meshgrid` (#PRNUM by @houko).
- Remove `kiln meshuvpack`, merged into `kiln uv -pack` (#PRNUM by @houko).
- Remove `kiln meshwall`, merged into `kiln arch` (#PRNUM by @houko).
- Remove `kiln fracture`, merged into `kiln destruct` (#PRNUM by @houko).
- Remove `kiln clothbake`, merged into `kiln clothsim` (#PRNUM by @houko).
- Remove `-from-sphere`, `-from-bounds`, `-from-radial`, `-from-hemisphere`, `-center` and `-up-bias` from `kiln transfer`, now done by `kiln normaledit` (#PRNUM by @houko).
- Remove `kiln haircard -mode fur-shells`, now done by `kiln fur -hair-mask` (#PRNUM by @houko).
