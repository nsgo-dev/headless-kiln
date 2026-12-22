### Added

- `kiln bake -device gpu|auto` path-traces lightmaps and light probes with native ray queries on the hardware GPU, 3 to 20 times faster than the CPU on large bakes on an Apple M4 Pro; the default stays `cpu`, bit-exact per GOARCH (#PRNUM by @houko)
