### Fixed

- Bevel after a CAD boolean: booleans return coplanar triangles joined into convex faces (about half the triangles), and a bevel moves coplanar faces together, so it stays manifold and removes the exact volume, including a bevel that ends partway along a cut edge (#95 by @houko).
- Size the bevel `clamp` from how far each corner actually travels, so a chamfer around a hole or a cylinder's rim is no longer cut short by its short edges (#95 by @houko).
- Check CAD watertightness over vertices welded by position after every op, report the op and part that broke it as `cad-non-manifold`, and keep `kiln cad -json`'s `watertight`, each part's flag and `topology` in agreement with the exported mesh (#95 by @houko).
- Warn with `cad-no-effect` when a `subtract` or `intersect` tool misses the part or a `bevel` selector matches no edge, and with `cad-bevel-clamped` when `clamp` narrows a bevel, stating both widths (#95 by @houko).
- Union solids that touch along a shared face, such as a bar resting on a post, instead of failing as non-manifold: a cut lying along a triangle's edge no longer ends short from rounding (#95 by @houko).
- Tag the walls a `subtract` cuts as `inner`, so `outer_rim` no longer picks bore rims (#95 by @houko).
