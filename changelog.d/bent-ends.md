### Fixed

- Lay a sculpt panel with `conform` on a separate group, such as a patch on a hat, where it was refused before (#3790 by @houko)
- Cut the ends of CAD lofts that bend, such as feathers, scales and curved plates, without a triangle that reaches out through the wall, so they bound a solid (#3790 by @houko)
- Take `at=` in a camera of `kiln review -at` and `kiln views -views`, as in `'orbit=75,10 at=0.5,0.9,-0.3,0.6'`, with the radius to show as the fourth number (#3790 by @houko)
- Point the guesses `simplify`, `decimate` and `reduce` to `kiln mesh in.glb -target-tris`, which keeps textures, skin and clips (#3790 by @houko)
