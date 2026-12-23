### Fixed

- `.blend` import runs a curve or surface object's hooks, and the deform modifiers before the last hook or set to Apply on Spline, on its control points before tessellating it, placing its automatic and vector handles again, so a hooked point moves its whole bevelled section as in Blender (#3082 by @houko)
