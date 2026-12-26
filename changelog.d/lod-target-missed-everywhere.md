### Added

- Add the reached ratio to `kiln lodgen -json` (`targetTriangles` and `ratioReached` per level), `kiln mesh -decimate` and `-target-tris` (`decimation`) and `kiln mesh -lods` (`ratioReached` per level). (#3433 by @houko)

### Fixed

- Warn with `lod-target-missed` when a `kiln lodgen` level, `kiln mesh -decimate` or `-target-tris`, or a `-lods` ratio keeps more than 10% above the triangles asked, instead of labelling it with the ratio it never reached. (#3433 by @houko)
