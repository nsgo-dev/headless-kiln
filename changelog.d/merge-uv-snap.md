### Added

- `kiln uvfix -texel-density` scales a whole UV layout to a texel density in px/m on a `-tex-size` texture (#3475 by @houko)
- `kiln uvfix -match` limits a transform to the materials whose name contains a text (#3475 by @houko)
- `kiln meshquantize` picks the axes and rounding of `-grid` with `-axes` and `-mode`, snaps UVs with `-uv-grid` or `-texel-size`, sets the model on the ground with `-ground` and smooths normals across seams with `-smooth-seams` (#3475 by @houko)

### Changed

- `kiln uvfix` and `kiln meshquantize` write every mesh format to `-o`, not only `.glb` (#3475 by @houko)
- `kiln meshskinfix` reads every model format, including a `.gltf` whose weights are too broken to load (#3475 by @houko)
- `kiln rigcheck` names the `kiln meshskinfix` command that repairs the skin weights it finds broken (#3475 by @houko)

### Removed

- Remove `kiln meshuvtile`, merged into `kiln uvfix`, and `kiln meshalign`, merged into `kiln meshquantize`; running one fails with the command and flags to use instead (#3475 by @houko)
- Remove `-fix` and its `-o` from `kiln rigcheck`, which only checks now; run `kiln meshskinfix` (#3475 by @houko)
