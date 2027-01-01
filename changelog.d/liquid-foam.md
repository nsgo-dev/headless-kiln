### Added

- Add spray, foam and bubbles to `kiln liquidsim` where liquid traps air and waves break, with `-foam` to set how much (#3723 by @houko)
- Write a picture of six moments beside the `.glb` of `kiln liquidsim`, with `-sheet` to move or skip it (#3723 by @houko)
- Keep the obstacles in the `.glb` of `kiln liquidsim -scene` (#3723 by @houko)
- Raise the limit of `kiln liquidsim -resolution` from 128 to 256 cells (#3723 by @houko)

### Changed

- Write `kiln liquidsim` files at a quarter to three fifths of their size, with quantized vertices and merged triangles (#3723 by @houko)
- Draw the liquid of `kiln liquidsim` as clear water that darkens with depth (#3723 by @houko)
- Simulate at 64 cells unless `kiln liquidsim -resolution` is given (#3723 by @houko)
- Simulate liquids of 128 cells in `kiln liquidsim` in less than half the processor time (#3723 by @houko)

### Fixed

- Let liquid fall off ceilings in `kiln liquidsim` instead of hanging there (#3723 by @houko)
- Pour as much as a stream of its size carries from `kiln liquidsim` inflows, evenly (#3723 by @houko)
- Lay liquid against the obstacles that hold it in `kiln liquidsim` without a gap (#3723 by @houko)
- Open models that decode to more than 128 MiB, up to 8 GiB (#3723 by @houko)
- Render the same frames of a model in `kiln frames` whatever the number of `-workers` or cores (#3723 by @houko)
