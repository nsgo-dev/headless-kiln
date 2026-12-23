### Changed

- `kiln laplacian` `-anchor`/`-handle` and `kiln maskextract -mask` write a box as six numbers, `box:x0,y0,z0,x1,y1,z1`, as `kiln inset -faces` does; the old `box:min..max` form exits with a usage error that spells the six-number form (#3151 by @houko)
- `kiln laplacian` names a `-groups` vertex group `group:<name>`, as `kiln hook` does, and a bare name now exits with a usage error that suggests `group:<name>`; `kiln inset` and `kiln meshextrude` `-faces` take `joint:<name>` and `color:r|g|b|a` without the `group:` prefix, which now exits with a usage error naming the form without it (#3151 by @houko)
