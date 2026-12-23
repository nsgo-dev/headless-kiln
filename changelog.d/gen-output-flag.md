### Changed

- Every `kiln gen mesh` and `kiln gen tex` generator, every mesh and texture tool, `kiln bake` and `kiln enginesound` take their output as `-o` instead of `-out`, which now fails with a pointer to `-o`, and generators name themselves in usage and error messages as `kiln gen mesh <kind>` or `kiln gen tex <kind>` (#2952 by @houko)
