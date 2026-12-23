### Added

- `kiln lattice -lattice <file.lattice.yaml>` bends a model with a `*.lattice.yaml` grid, bernstein or linear with `delta` offsets, as `kiln mesh -lattice` does, and reports it as `kiln lattice` reports its own grids; `-points-file` reads each offset from `delta`, as a `*.lattice.yaml` names it, and still reads `offset` (#3157 by @houko)
