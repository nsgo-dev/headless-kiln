### Added

- A sculpt material named `fur` grows an animal's short fur by itself, lying away from the nose over the whole body, without gloss and with no more triangles than the mesh (#3800 by @houko)
- A group of a sculpt takes a `fur` key of its own, such as a mane in the body's colour (#3800 by @houko)
- The `comb` of fur takes strokes over the body besides one direction (#3800 by @houko)

### Changed

- `kiln mesh -decimate` and `-target-tris` thin fur by whole shells, so a decimated model still looks furry, and warn `mesh-fur-dropped` when too few are left (#3800 by @houko)
- Clay, matcap and the other views of a model's bare surface leave its fur out (#3800 by @houko)

### Fixed

- Stripes, brows and other fine markings show their edges in fur instead of blurring across its shells (#3800 by @houko)
- Skin no longer shows through fur on ears and other thin parts (#3800 by @houko)
