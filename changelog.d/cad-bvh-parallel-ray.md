### Fixed

- Stop CAD ray casts (print checks, wall thickness, inside tests) and the `vtxbake`, `vcol`, `meshcolorbake` and `lightbake` occlusion rays from missing hits for a ray that runs parallel to a BVH box face and starts on it (#2202 by @houko).
