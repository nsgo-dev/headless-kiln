### Added

- `kiln inspect -topology` measures all meshes of a model or scene welded together as `modelTopology`, with duplicate and degenerate triangles, inconsistently wound edges and the Euler characteristic, and counts duplicate triangles and inconsistent edges per object (#PR by @houko)
- `kiln check` gates `-require-whole-watertight`, `-no-nonmanifold`, `-no-degenerate` and `-require-unit-uv`, which judge all meshes of a model together (#PR by @houko)
- `kiln inspect -json` reports a model file's size and skin count (#PR by @houko)

### Removed

- `kiln meshinfo` and `kiln manifold`: run `kiln inspect -topology` for the numbers, `kiln check` for the gates and `kiln meshclean` for the repair; the old names exit 2 with the mapping (#PR by @houko)
