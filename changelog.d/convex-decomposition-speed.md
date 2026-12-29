### Changed

- `kiln hull` warns `collider-too-dense` about a convex collider with more than 255 vertices, and `-max-hull-verts` limits the hull of `-mode convex` too (#NUM by @houko)

### Fixed

- `kiln lodpack`, `kiln hull -mode decompose`, `oriented-boxes` and `capsules`, and `kiln collision` finish in seconds on dense models that took minutes (#NUM by @houko)
- Convex hulls of parts cut at a slant no longer fold over themselves and measure up to twice their volume, so decomposed colliders stop missing good cuts (#NUM by @houko)
