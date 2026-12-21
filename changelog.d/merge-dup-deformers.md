### Added

- Add `-curve`, `-bend-axis` and `-pivot` to `kiln bend` (#2776 by @houko).
- Add `-center centroid` and `-center origin` to `kiln cast` (#2776 by @houko).
- Add crossed waves (`-mode crossed`) to `kiln wave` (#2776 by @houko).
- Add `-channel`, `-wrap`, `-noise turbulence`, `-pin-bottom` and `-pin-margin` to `kiln displace` (#2776 by @houko).
- Add cage presets, cage corner flags and `-interp smooth` to `kiln lattice` (#2776 by @houko).
- Let `kiln shrinkwrap` drape onto a heightmap target with `-terrain-size`, `-terrain-height`, `-heightmap-res` and `-preserve-height` (#2776 by @houko).
- Add `-weight cotangent|uniform` to `kiln smooth` (#2776 by @houko).
- Deform LODs in `kiln bend`, `cast`, `wave`, `displace`, `shrinkwrap` and `smooth` (#2776 by @houko).

### Removed

- Remove `kiln meshbend`, `kiln meshtaper` and `kiln meshtwist`, merged into `kiln bend` (#2776 by @houko).
- Remove `kiln meshspherize`, merged into `kiln cast` (#2776 by @houko).
- Remove `kiln meshwave`, merged into `kiln wave` (#2776 by @houko).
- Remove `kiln meshdisplace` and `kiln meshnoise`, merged into `kiln displace` (#2776 by @houko).
- Remove `kiln meshlattice`, merged into `kiln lattice` (#2776 by @houko).
- Remove `kiln meshshrinkwrap`, merged into `kiln shrinkwrap` (#2776 by @houko).
- Remove `kiln meshrelax`, merged into `kiln smooth` (#2776 by @houko).
