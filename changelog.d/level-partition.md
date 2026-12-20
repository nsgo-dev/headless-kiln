### Added

- Add `kiln export -level nsgo -partition` and `kiln partition -engine nsgo`, which write an NSGo Game level's World Partition block with a far grid for HLOD proxies and large landmarks, pin objects to a grid or `alwaysLoaded`, report each cell's objects and estimated GPU memory against `-cell-budget`, and draw a top-down `<name>.partition.png` of the cells loaded around a source. (#2625 by @houko)
