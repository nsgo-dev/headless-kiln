### Added

- Add `boolean`, `bevel`, `remesh`, `wireframe`, `catmull_clark` and `scatter` steps to `kiln stack`, each writing what its standalone command writes, and `attribute` steps (set, read, math, curvature, AO, noise and distance) whose values later steps take as `mask: attr:<name>`. (#2717 by @houko)
