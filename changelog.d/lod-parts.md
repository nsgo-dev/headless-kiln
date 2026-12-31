### Added

- `kiln meshlodcheck` compares each level's picture with LOD0's and fails levels that lost bolts or have folded faces, spikes, holes, or an outline or shading too far off, unless `-look=false` (#3577 by @houko)
- `kiln lodgen`, `lodpack` and `mesh` take `-keep-hidden` to keep the pieces inside a model that simplified levels leave out (#3577 by @houko)

### Changed

- `kiln lodgen`, `lodpack` and `mesh -decimate`, `-target-tris` and `-lods` simplify a model piece by piece, so turned bodies, bolts and pipes lose whole sides and rings instead of tearing (#3577 by @houko)
- Simplified levels leave out the pieces nothing outside the model sees, and say how many (#3577 by @houko)
