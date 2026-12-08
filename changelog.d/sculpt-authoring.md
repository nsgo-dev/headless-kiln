### Added

- Lay sculpt `repeat` copies along a curve or named tube by arc length, with keyed per-copy values and `alternate` overrides.
- Orient sculpt frames and poses by an `x` axis with `up`, or by a `lookAt` point, instead of Euler `rot`.
- Let a sculpt tube point name its own `frame`, so posing that frame bends the tube.
- Share a sculpt's `triangles` budget among separate shells by surface area, and report each surface's area.
- Label unnamed sculpt primitives by group or frame and shape, merge mirrored fragment warnings, and suggest `surface: separate` for thin grouped parts.
- Add `kiln sculpt -view` to turn the preview to a preset (front, side, top, iso and others) or to `az,el` degrees.

### Changed

- Extract the main sculpt surface and its separate shells in parallel, with output identical to a serial run.
