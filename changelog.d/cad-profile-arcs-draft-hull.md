### Added

- CAD profiles and holes take `{arc: [x, y], radius: r | through: [x, y]}` arcs, `{fillet: r}` corners and whole `{rect: [w, h], radius}`, `{circle: r}` and `{slot: [length, r]}` shapes (#N by @houko).
- Add the CAD `draft` op, which tilts vertical faces by an angle about a neutral height, and `hull`, the convex hull of a part and its tools (#N by @houko).
- CAD booleans take `clearance` to grow their tools for a fit tolerance (#N by @houko).
