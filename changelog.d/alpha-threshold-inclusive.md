### Changed

- Make `dilate -alpha-threshold` the lowest alpha that counts, as on `texoutline` and `texquantize`: pixels whose alpha equals the threshold now count as opaque (inside) where they used to count as transparent, the range is 1..255 and the default 1 keeps every pixel above alpha 0, so an old threshold of N is now N+1 (#3178 by @houko)
