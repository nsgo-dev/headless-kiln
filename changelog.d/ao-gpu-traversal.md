### Added

- `kiln cad -bake-ao` and `-vertex-ao` and `kiln vcolor`'s `ao` fields take `-device gpu|auto` to trace their occlusion rays on the hardware GPU through the `bakemaps` traversal, 3 to 20 times faster than the CPU on an Apple M4 Pro; the default stays `cpu`, bit-exact per GOARCH (#PRNUM by @houko)

### Changed

- `kiln vcolor` traces vertex ambient occlusion on every core, about 5 to 12 times faster, and `kiln cad -vertex-ao` hands its rays to the cores more evenly, about twice as fast, both with unchanged output (#PRNUM by @houko)
