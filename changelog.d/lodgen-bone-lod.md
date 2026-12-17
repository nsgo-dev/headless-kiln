### Added

- `kiln lodgen -bone-lod level:groups` drops finger, face, twist and helper joints (or joints matching a glob) from coarser levels, and `-bone-lod-min-weight` drops joints with little influence, folding their weights into the nearest kept ancestor and writing each level a skin of the kept joints that NSGo Game binds to the full skeleton (#2295 by @houko).
