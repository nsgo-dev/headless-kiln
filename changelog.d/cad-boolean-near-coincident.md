### Fixed

- Keep CAD booleans watertight where a seam nearly coincides with a facet, such as a pipe tee whose branch radius or bore is within 1e-5 to 1e-4 of the run's at 64 to 256 segments, instead of failing with `cad-non-manifold` (#129 by @houko).
