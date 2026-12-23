### Changed

- `kiln lodpack -budget` takes the platform budgets of `kiln check -budget` (`mobile`, `web`, `vr`, `nsgo`, `desktop`, `console`, `hero`) and holds LOD0 to the same triangles, vertices and materials, so `mobile` now allows 15,000 triangles instead of 5,000; the default is `nsgo`, and `indie` and `aaa` fail with a pointer to `nsgo` and `desktop` (#3019 by @houko)
