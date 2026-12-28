### Fixed

- `kiln mesh -lods`, `-decimate` and `-target-tris` share the triangles they keep among a model's parts by the error each would suffer, as `kiln lodgen` does, so thin parts keep their shape (#3528 by @houko)
- A `kiln lodgen` or `kiln lodpack` level whose triangle count is out of reach no longer collapses its other parts to make up for the ones that have no triangles to spare (#3528 by @houko)
- `kiln mesh -protect` decimates after `-array`, `-solidify`, `-displace` and the other modifiers that move or add geometry, as it does without `-protect`, so the triangle budget covers what they make (#3528 by @houko)
